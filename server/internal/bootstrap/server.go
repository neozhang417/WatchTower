package bootstrap

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"watchtower.local/server/internal/config"
	"watchtower.local/server/internal/infrastructure"
	store "watchtower.local/server/internal/repository/mysql"
	"watchtower.local/server/internal/router"
	"watchtower.local/server/internal/service"
	"watchtower.local/server/internal/worker"
)

func Run(ctx context.Context) error {
	c, err := config.Load()
	if err != nil {
		return err
	}
	db, err := infrastructure.Open(c)
	if err != nil {
		return err
	}
	defer db.Close()
	orm, err := infrastructure.ORM(db)
	if err != nil {
		return err
	}
	repo := store.New(orm, c)
	defer repo.Close()
	a := service.New(c, repo)
	s := http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", c.Port), Handler: router.New(c, a), ReadHeaderTimeout: c.HeaderTimeout, ReadTimeout: c.ReadTimeout}
	ln, err := net.Listen("tcp", s.Addr)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan struct{})
	go func() { worker.Run(ctx, c, a); close(done) }()
	log.Print("Watchtower ", s.Addr)
	stopped := make(chan error, 1)
	go func() { stopped <- s.Serve(ln) }()
	select {
	case <-ctx.Done():
		shutdown, stop := context.WithTimeout(context.Background(), c.ReadTimeout)
		defer stop()
		err = s.Shutdown(shutdown)
		if err != nil {
			_ = s.Close()
		}
	case err = <-stopped:
		cancel()
	}
	<-done
	return err
}
