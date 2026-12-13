// Package redis deals with redis
package redis

import (
	"context"
	"github.com/redis/go-redis/v9"
)

func Redisconn(redisurl string) (*redis.Client, error) {
	conn, err := redis.ParseURL(redisurl)
	if err != nil {
		return nil, err
	}
	client := redis.NewClient(conn)
	if err := client.Ping(context.Background()).Err(); err != nil {
		_ = client.Close()
		return nil, err
	}
	return client, nil
}
