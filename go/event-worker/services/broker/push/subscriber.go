package push

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"io"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vinnedev/boilerplates/go/event-worker/services/broker"
)

const (
	HeaderMessageID  = "X-Message-Id"
	HeaderMessageKey = "X-Message-Key"
	HeaderAttempt    = "X-Attempt"
)

var (
	ErrAlreadySubscribed = errors.New("push subscriber already subscribed")
	ErrNotSubscribed     = errors.New("push subscriber is not subscribed")
)

var forwardedHeaders = []string{"traceparent", "tracestate"}

type Subscriber struct {
	config      Config
	logger      *slog.Logger
	tokenDigest [sha256.Size]byte
	mu          sync.RWMutex
	deliveries  chan<- broker.Delivery
	stopped     chan struct{}
}

func NewSubscriber(cfg Config, logger *slog.Logger) (*Subscriber, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return &Subscriber{
		config:      cfg,
		logger:      logger,
		tokenDigest: sha256.Sum256([]byte(cfg.BearerToken)),
	}, nil
}

func (s *Subscriber) Path() string {
	return s.config.Path
}

func (s *Subscriber) Subscribe(ctx context.Context, deliveries chan<- broker.Delivery) error {
	stopped := make(chan struct{})

	s.mu.Lock()

	if s.deliveries != nil {
		s.mu.Unlock()

		return ErrAlreadySubscribed
	}

	s.deliveries = deliveries
	s.stopped = stopped
	s.mu.Unlock()

	s.logger.Info("push subscription started", slog.String("path", s.config.Path))

	<-ctx.Done()
	close(stopped)

	s.mu.Lock()
	s.deliveries = nil
	s.mu.Unlock()

	return nil
}

func (s *Subscriber) Subscribed() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.deliveries != nil
}

func (s *Subscriber) Ping(context.Context) error {
	return nil
}

func (s *Subscriber) Close() error {
	return nil
}

func (s *Subscriber) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")

	if status := s.reject(request); status != 0 {
		writer.WriteHeader(status)

		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, s.config.MaxBodyBytes))
	if err != nil {
		writer.WriteHeader(readFailureStatus(err))

		return
	}

	current := newDelivery(toMessage(request, body))

	if !s.handOff(request.Context(), current) {
		writeDecision(writer, decision{status: http.StatusServiceUnavailable, retryAfter: time.Second})

		return
	}

	select {
	case result := <-current.settled:
		writeDecision(writer, result)
	case <-request.Context().Done():
	}
}

func (s *Subscriber) reject(request *http.Request) int {
	if request.Method != http.MethodPost {
		return http.StatusMethodNotAllowed
	}

	if !s.authorized(request) {
		return http.StatusUnauthorized
	}

	mediaType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return http.StatusUnsupportedMediaType
	}

	if request.URL.RawQuery != "" {
		return http.StatusBadRequest
	}

	return 0
}

func (s *Subscriber) authorized(request *http.Request) bool {
	token, found := strings.CutPrefix(request.Header.Get("Authorization"), "Bearer ")
	if !found {
		return false
	}

	digest := sha256.Sum256([]byte(token))

	return subtle.ConstantTimeCompare(digest[:], s.tokenDigest[:]) == 1
}

func (s *Subscriber) handOff(ctx context.Context, current *delivery) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.deliveries == nil {
		return false
	}

	timer := time.NewTimer(s.config.WaitTimeout)
	defer timer.Stop()

	select {
	case s.deliveries <- current:
		return true
	case <-s.stopped:
		return false
	case <-ctx.Done():
		return false
	case <-timer.C:
		return false
	}
}

func toMessage(request *http.Request, body []byte) broker.Message {
	headers := make(map[string]string, len(forwardedHeaders))

	for _, name := range forwardedHeaders {
		if value := request.Header.Get(name); value != "" {
			headers[name] = value
		}
	}

	return broker.Message{
		ID:        request.Header.Get(HeaderMessageID),
		Key:       request.Header.Get(HeaderMessageKey),
		Body:      body,
		Headers:   headers,
		Attempt:   attempt(request.Header.Get(HeaderAttempt)),
		Timestamp: time.Now().UTC(),
	}
}

func attempt(value string) int {
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 1
	}

	return max(parsed, 1)
}

func readFailureStatus(err error) int {
	var tooLarge *http.MaxBytesError

	if errors.As(err, &tooLarge) {
		return http.StatusRequestEntityTooLarge
	}

	return http.StatusBadRequest
}

func writeDecision(writer http.ResponseWriter, result decision) {
	if result.retryAfter > 0 {
		seconds := int64(math.Ceil(result.retryAfter.Seconds()))
		writer.Header().Set("Retry-After", strconv.FormatInt(seconds, 10))
	}

	writer.WriteHeader(result.status)
}
