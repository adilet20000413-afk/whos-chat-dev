package main

import (
 "context"
 "log"
 "net/http"
 "os"
 "time"

 "github.com/jackc/pgx/v5/pgxpool"
)

func main() {
 ctx := context.Background()
 dsn := os.Getenv("DATABASE_URL")
 if dsn == "" { log.Fatal("DATABASE_URL is required") }
 db, err := pgxpool.New(ctx, dsn)
 if err != nil { log.Fatal(err) }
 defer db.Close()
 if err := db.Ping(ctx); err != nil { log.Fatal(err) }

 mux := http.NewServeMux()
 mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
  w.Header().Set("Content-Type", "application/json")
  w.Write([]byte(`{"ok":true,"service":"whos-chat"}`))
 })
 mux.Handle("/", http.FileServer(http.Dir("web")))
 port := os.Getenv("PORT")
 if port == "" { port = "8080" }
 srv := &http.Server{Addr: ":"+port, Handler:mux, ReadHeaderTimeout:5*time.Second}
 log.Printf("WHO'S CHAT listening on :%s", port)
 log.Fatal(srv.ListenAndServe())
}
