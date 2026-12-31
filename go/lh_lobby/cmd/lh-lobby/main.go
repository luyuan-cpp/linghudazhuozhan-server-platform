package main

import (
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/luyuan-cpp/linghudazhuozhan-server-platform/go/lh_lobby/internal/lobby"
)

func main() {
	addr := strings.TrimSpace(os.Getenv("LH_LOBBY_ADDR"))
	if addr == "" {
		addr = "127.0.0.1:19480"
	}
	env := strings.ToLower(strings.TrimSpace(os.Getenv("LH_ENV")))
	secret := strings.TrimSpace(os.Getenv("LH_SHARED_SECRET"))
	if secret == "" {
		if env == "production" {
			log.Fatal("LH_SHARED_SECRET is required when LH_ENV=production")
		}
		secret = "dev-linghudazhuozhan-shared-secret-local-only"
	}
	if env == "production" && (len(secret) < 24 || strings.HasPrefix(secret, "dev-")) {
		log.Fatal("LH_SHARED_SECRET must be >=24 chars and non-dev in production")
	}

	battleInternal := strings.TrimSpace(os.Getenv("LH_BATTLE_INTERNAL_URL"))
	if battleInternal == "" {
		battleInternal = "http://127.0.0.1:19500"
	}
	battlePublicWS := strings.TrimSpace(os.Getenv("LH_BATTLE_PUBLIC_WS_URL"))
	if battlePublicWS == "" {
		battlePublicWS = "ws://127.0.0.1:19500"
	}
	selfURL := strings.TrimSpace(os.Getenv("LH_PUBLIC_SELF_URL"))
	if selfURL == "" {
		if strings.HasPrefix(addr, ":") {
			selfURL = "http://127.0.0.1" + addr
		} else {
			selfURL = "http://" + addr
		}
	}

	channels, err := lobby.ChannelConfig(env, os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	svc, err := lobby.NewService(lobby.Config{
		Channels:          channels,
		SharedSecret:      secret,
		BattleInternalURL: battleInternal,
		BattlePublicWSURL: battlePublicWS,
		PublicSelfURL:     selfURL,
		StateFile:         strings.TrimSpace(os.Getenv("LH_STATE_FILE")),
	})
	if err != nil {
		log.Fatalf("[lh-lobby] init failed: %v", err)
	}
	log.Printf("[lh-lobby] listening on %s (env=%s, battle=%s)", addr, env, battleInternal)
	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           svc.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	if err := httpSrv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
