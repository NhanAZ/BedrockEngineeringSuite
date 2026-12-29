// This example runs an offline, loopback-only Bedrock session.
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	listener "github.com/NhanAZ/BedrockEngineeringSuite/api/listener/v1"
	session "github.com/NhanAZ/BedrockEngineeringSuite/api/session/v1"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func run(ctx context.Context) error {
	profile := session.Profiles()[0].ID
	l, err := listener.Listen(ctx, listener.Options{ProfileID: profile, Address: "127.0.0.1:0", AllowOffline: true})
	if err != nil {
		return err
	}
	defer func() { _ = l.Close() }()
	server := make(chan error, 1)
	go func() {
		s, err := l.Accept(ctx)
		if err != nil {
			server <- err
			return
		}
		defer func() { _ = s.Close() }()
		c := s.Connection()
		if err := c.StartGameContext(ctx, minecraft.GameData{WorldName: "Local fixture", EntityUniqueID: 1, EntityRuntimeID: 1}); err != nil {
			server <- err
			return
		}
		if err := c.WritePacket(&packet.Text{TextType: packet.TextTypeRaw, Message: "hello from the fixture"}); err != nil {
			server <- err
			return
		}
		if err := c.Flush(); err != nil {
			server <- err
			return
		}
		<-c.Context().Done()
		server <- nil
	}()
	c, err := session.Connect(ctx, session.Options{ProfileID: profile, Target: session.Target{Address: l.Addr().String()},
		Authentication: session.Authentication{OfflineName: "Fixture"}})
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	for {
		o, err := c.Next(ctx)
		if err != nil {
			return err
		}
		if o.Kind == "text" {
			fmt.Println(o.Message)
			if err := c.Close(); err != nil {
				return err
			}
			select {
			case err := <-server:
				return err
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}
