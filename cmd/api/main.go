package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/datdev2409/lab-admin-go/internal/db"
	"github.com/datdev2409/lab-admin-go/internal/handlers"
	"github.com/datdev2409/lab-admin-go/internal/logger"
	"github.com/datdev2409/lab-admin-go/internal/storage"
	"github.com/joho/godotenv"
	"go.uber.org/zap"
)

type DBConfig struct {
	Addr string
	Port int
}

type Config struct {
	Env  string
	Port string
	DB   *DBConfig
}

type Application struct {
	Config  *Config
	Handler http.Handler
}

func (app *Application) Init(config *Config, handler http.Handler) {
	app.Config = config
	app.Handler = handler
}

func (app *Application) Start(ctx context.Context) error {
	server := &http.Server{Addr: ":" + app.Config.Port, Handler: app.Handler}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	return serve(ctx, server, listener)
}

func serve(ctx context.Context, server *http.Server, listener net.Listener) error {
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- server.Serve(listener)
	}()

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		// Leave time to disconnect MongoDB within Cloud Run's 10-second window.
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return errors.Join(err, server.Close())
		}
		return nil
	}
}

func GetEnv(key, defaultValue string) string {
	if value, found := os.LookupEnv(key); found {
		return value
	}
	return defaultValue
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	err := godotenv.Load(".env")
	if err != nil {
		log.Println("No .env file found")
	}

	log := logger.Init()
	defer log.Sync()

	app := &Application{}

	// Init config
	config := &Config{
		Env:  os.Getenv("ENV"),
		Port: os.Getenv("SERVER_PORT"),
		DB: &DBConfig{
			Addr: os.Getenv("MONGODB_URI"),
		},
	}

	// Init storage
	mongoClient := db.NewMongoClient(config.DB.Addr)
	defer func() {
		disconnectCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := mongoClient.Disconnect(disconnectCtx); err != nil {
			log.Error("Mongo disconnect error", zap.Error(err))
		}
	}()

	store := storage.NewMongoStorage(mongoClient)
	handler := handlers.NewHandler(store, log)

	app.Init(config, handler.Router)

	log.Info("Server is running", zap.String("port", app.Config.Port))
	err = app.Start(ctx)
	if err != nil {
		log.Error("Server error", zap.Error(err))
	}
}
