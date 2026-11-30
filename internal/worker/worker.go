package worker

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/gptHarshit/olx-api/internal/imaging"
	"github.com/gptHarshit/olx-api/internal/jobs"
	"github.com/gptHarshit/olx-api/internal/storage"
)

const (
	maxattempts    = 3
	pollInterval   = time.Second * 3
	maxEdge        = 2048
	quality        = 85
	statusRejected = "rejected"
	statusReady    = "ready"
)

var ErrPermanent = errors.New("permanent failure")

func permanentf(format string, args ...any) error {
	return fmt.Errorf("%w:,%s", ErrPermanent, fmt.Sprintf(format, args...))
}

type Worker struct {
	db      *sql.DB
	storage *storage.Client
	logger  *slog.Logger
	done    chan struct{}
}

func New(db *sql.DB, storage *storage.Client, logger *slog.Logger) *Worker {
	return &Worker{
		db:      db,
		storage: storage,
		logger:  logger,
		done:    make(chan struct{}),
	}
}

func (w *Worker) Run(ctx context.Context) {
	defer close(w.done)
	w.logger.Info("Worker Started Successfully...")
	for {
		// agr hme kisi channel me data read bhi krna
		// hai or execution block bhi n hoto ashe karenge
		select {
		case <-ctx.Done():
			w.logger.Info("worker stopped")
			return
		default:
		}

		isEmpty, err := w.claimAndProcess(ctx)
		if err != nil {
			w.logger.Error("job failed", "err", err)
		}

		if isEmpty {
			select {
			case <-ctx.Done():
				w.logger.Info("worker stopped")
				return
			case <-time.After(pollInterval):
			}
		}

	}
}

func (w *Worker) claimAndProcess(ctx context.Context) (bool, error) {
	var (
		id       int64
		kind     string
		payload  []byte
		attempts int
	)

	err := w.db.QueryRowContext(ctx,
		`UPDATE jobs SET attempts = attempts + 1,
	run_after = NOW() + LEAST((INTERVAL '30 seconds') * POWER(2,attempts) , INTERVAL '1 hour')
	WHERE id = (SELECT id FROM jobs WHERE run_after <= NOW() AND attempts < $1 ORDER BY 
	run_after , id FOR UPDATE SKIP LOCKED LIMIT 1)
	RETURNING id, kind, payload, attempts`, maxattempts).Scan(&id, &kind, &payload, &attempts)

	if errors.Is(err, sql.ErrNoRows) {
		// means queue is empty
		w.logger.Info("queue is empty", "retry", pollInterval)
		return true, nil
	}

	if err != nil {
		return false, err
	}

	w.logger.Info("job processing started", "job_id", id, "kind", kind, "attempts", attempts)

	if err := w.process(ctx, id, kind, payload); err != nil {
		if errors.Is(err, ErrPermanent) || attempts >= maxattempts {
			// deadletters
			w.deadletter(ctx, id, kind, payload)
			return false, err
		}

		if _, err := w.db.ExecContext(ctx, `UPDATE jobs SET last_error = $1 WHERE id = $2`, err.Error(), id); err != nil {
			w.logger.Error("recording job error failed", "err", err)
		}
		return false, err
	}

	w.logger.Info("job completed", "job_id", id)
	return false, nil
}

func (w *Worker) process(ctx context.Context, jobID int64, kind string, payload []byte) error {
	switch kind {
	case jobs.KindProcessListingImage:
		var p jobs.ProcessImagePayload
		if err := json.Unmarshal(payload, &p); err != nil {
			return permanentf("ummarshal payload %v", err)
		}
		return w.processImage(ctx, jobID, p)

	// todo : Can add one more case of deadletter and
	// then send a notification to the teams if the job type is deadletter type job
	default:
		return permanentf("unknown job kind %q", kind)
	}

}

func (w *Worker) processImage(ctx context.Context, jobID int64, payload jobs.ProcessImagePayload) error {
	log := w.logger.With("job_id", jobID, "listing_id", payload.ListingID)
	//storingnal the fetched image from R2
	normalized := make([][]byte, 0, len(payload.Sources)) // tradeof :-  memory consumption
	for _, s := range payload.Sources {

		// fetching the data from R2
		raw, err := w.storage.Get(ctx, s.UploadKey)
		if err != nil {
			if errors.Is(err, storage.ErrNotFound) {
				log.Error("upload gone or never uploaded", "upload_key", s.UploadKey)
				return w.finish(ctx, jobID, payload.ListingID, statusRejected)
			}
			return fmt.Errorf("get uplaod %q: %w", s.UploadKey, err)
		}
		b, err := io.ReadAll(raw)
		raw.Close()
		if err != nil {
			return fmt.Errorf("read uplaod: %q: %w", s.UploadKey, err)
		}

		// normalizing the images after fetching
		out, err := imaging.Normalize(bytes.NewReader(b), maxEdge, quality)
		if err != nil {
			return permanentf("normalize %q, %v", s.UploadKey, err)
		}

		normalized = append(normalized, out)
	}

	for i, img := range normalized {
		key := payload.Sources[i].ObjectKey
		// put normalized image into R2
		if err := w.storage.Put(ctx, key, "image/jpeg", bytes.NewReader(img)); err != nil {

			return fmt.Errorf("put:%q: %w", key, err)
		}
	}
	return w.finish(ctx, jobID, payload.ListingID, statusReady)

}

func (w *Worker) finish(ctx context.Context, jobID int64, listingID uuid.UUID, status string) error {
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		w.logger.Error("begin transaction at : finish failed", "err", err)
		return fmt.Errorf("begin Tx: %w", err)
	}

	defer func() {
		_ = tx.Rollback()
	}()

	if _, err := tx.ExecContext(ctx, `UPDATE listings SET status = $1 WHERE id = $2`, status, listingID); err != nil {
		return fmt.Errorf("update listing %q status %q: %w", listingID, status, err)
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM jobs WHERE id = $1`, jobID); err != nil {
		return fmt.Errorf("delete job %d status %q: %w", jobID, status, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit : %w", err)
	}
	return nil
}

func (w *Worker) deadletter(ctx context.Context, jobId int64, kind string, payload []byte) {
	// 1 this we can implement , make a job and put in into jobs table
	// 2 delete the job and mark listing as rejected

	// first check if listings id exists yes -> call finish if no -> delete the job
	log := w.logger.With("job_id", jobId, "kind", kind)
	listingID, ok := w.listingIdFor(kind, payload)
	if !ok {
		log.Error("job dead lettered no resolvable listing")
		if _, err := w.db.ExecContext(ctx, `DELETE FROM jobs WHERE id = $1`, jobId); err != nil {
			log.Error("deleting dead job failed", "err", err)
		}
		return
	}

	log.Error("job dead-lettered", "listing_id", listingID)
	if err := w.finish(ctx, jobId, listingID, statusRejected); err != nil {
		log.Error("dead lettering failed", "err", err)
	}
}

func (w *Worker) listingIdFor(kind string, payload []byte) (uuid.UUID, bool) {
	switch kind {
	case jobs.KindProcessListingImage:
		var p jobs.ProcessImagePayload
		if err := json.Unmarshal(payload, &p); err != nil {
			return uuid.Nil, false
		}
		return p.ListingID, true
	default:
		return uuid.Nil, false
	}
}

func (w *Worker) Done() <-chan struct{} {
	return w.done
}
