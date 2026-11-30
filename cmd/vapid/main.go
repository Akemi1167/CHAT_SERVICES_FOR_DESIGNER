// Command vapid sinh cap khoa VAPID cho Web Push, in ra dang dong .env.
//
//	go run ./cmd/vapid            (hoac: make vapid)
//
// Moi moi truong (local / staging / prod) dung 1 cap rieng. DOI khoa = moi dang ky
// cu tren trinh duyet het hieu luc (FE tu dang ky lai lan mo app tiep theo).
package main

import (
	"fmt"
	"os"

	"github.com/abc-workspace/chat-service/internal/webpush"
)

func main() {
	pub, priv, err := webpush.GenerateKeys()
	if err != nil {
		fmt.Fprintln(os.Stderr, "sinh khoa that bai:", err)
		os.Exit(1)
	}
	if err := webpush.ValidateKeys(pub, priv); err != nil {
		fmt.Fprintln(os.Stderr, "khoa vua sinh khong hop le:", err)
		os.Exit(1)
	}
	fmt.Println("# Dan vao .env (WEBPUSH_VAPID_PRIVATE_KEY la bi mat — khong commit)")
	fmt.Println("WEBPUSH_ENABLED=true")
	fmt.Println("WEBPUSH_VAPID_PUBLIC_KEY=" + pub)
	fmt.Println("WEBPUSH_VAPID_PRIVATE_KEY=" + priv)
	fmt.Println("WEBPUSH_SUBJECT=mailto:ops@example.com")
}
