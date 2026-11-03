package main

import (
	"context"
	"fmt"
	"net/http"
)

// --> [Setup Time] RequestId function wrap hone ke liye call hua!
// --> [Setup Time] Server Ready hai port 8088 par...
// --> [Step 2] Actual Request aayi! Middleware ka andar wala function chala
// --> [Step 3] UserHandler chala!
// --> [Step 3] Logs: [ReqID: req-101] User ka name mila: Harshit
// --> [Step 4] UserHandler ka kaam khatam, wapas middleware me execution aayi!

// 1. Aapka Main Business Logic Handler (jaise lh.List)
func UserHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Println("--> [Step 3] UserHandler chala!")

	// Context se Request ID nikaali jo middleware ne pack ki thi
	reqID := r.Context().Value("requstCtxId")
	name := "Harshit" // user ka name

	fmt.Printf("--> [Step 3] Logs: [ReqID: %v] User ka name mila: %s\n", reqID, name)
	w.Write([]byte("Hello, " + name))
}

// 2. Aapka Middleware
func RequestId(next http.Handler) http.Handler {
	fmt.Println("--> [Setup Time] RequestId function wrap hone ke liye call hua!")

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Println("--> [Step 2] Actual Request aayi! Middleware ka andar wala function chala")

		// ID create ki
		id := "req-101"

		// Context me pack kiya
		ctx := context.WithValue(r.Context(), "requstCtxId", id)

		// Agle handler (UserHandler) ko bola: "Apna kaam karo"
		next.ServeHTTP(w, r.WithContext(ctx))

		fmt.Println("--> [Step 4] UserHandler ka kaam khatam, wapas middleware me execution aayi!")
	})
}

func main() {
	mux := http.NewServeMux()

	// SETUP PHASE (Server start hone se pehle)

	mux.Handle("GET /user", RequestId(http.HandlerFunc(UserHandler)))

	fmt.Println("--> [Setup Time] Server Ready hai port 8088 par...")
	http.ListenAndServe(":8088", mux)
}
