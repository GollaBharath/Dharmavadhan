package jobs

import (
	"log/slog"
	"strings"

	"github.com/hibiken/asynq"
)

// StartWorker launches the Asynq background worker.
// It blocks — run in a goroutine.
func StartWorker(redisURL string, handler *VoiceHandler) error {
	srv := asynq.NewServer(
		asynq.RedisClientOpt{Addr: redisURLToAddr(redisURL)},
		asynq.Config{
			Concurrency: 3, // max 3 concurrent TTS jobs (RAM constraint on home server)
			Queues: map[string]int{
				"voice":   10,
				"default": 5,
			},
		},
	)

	mux := asynq.NewServeMux()
	mux.HandleFunc(TaskVoiceGenerate, handler.ProcessTask)

	slog.Info("Asynq worker starting", "queue", "voice")
	return srv.Run(mux)
}

// NewAsynqClient creates an Asynq client for enqueuing jobs.
func NewAsynqClient(redisURL string) *asynq.Client {
	return asynq.NewClient(asynq.RedisClientOpt{Addr: redisURLToAddr(redisURL)})
}

// redisURLToAddr strips redis:// scheme for Asynq (expects bare host:port).
func redisURLToAddr(url string) string {
	if strings.HasPrefix(url, "redis://") {
		rest := url[8:]
		// Strip auth prefix if present: user:pass@host:port → host:port
		if at := strings.LastIndex(rest, "@"); at >= 0 {
			rest = rest[at+1:]
		}
		return rest
	}
	return url
}
