// Package main provides the Caduceus CLI entrypoint, a bidirectional Model Context
// Protocol (MCP) server supporting peer-to-peer task delegation and messaging over
// mutual TLS (mTLS 1.3) transports.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Uhm-why/caduceus/internal/auth"
	"github.com/Uhm-why/caduceus/internal/config"
	"github.com/Uhm-why/caduceus/internal/mailbox"
	"github.com/Uhm-why/caduceus/internal/mcp"
	"github.com/Uhm-why/caduceus/internal/peer"
)

// main is the entry point for Caduceus. It parses CLI arguments to dispatch the
// "init", "trust", and "auth" subcommands or load runtime configuration, initializes the
// local Maildir mailbox and peer session, optionally starts the TLS listener, and
// serves the stdio MCP bridge until terminated.
func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "help", "-h", "--help":
			printUsage()
			return
		case "init":
			runInit(os.Args[2:])
			return

		case "trust":
			runTrust(os.Args[2:])
			return

		case "auth":
			runAuth(os.Args[2:])
			return
		}
	}

	cfg, err := config.ParseAndLoad(os.Args[1:])
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		log.Fatalf("Invalid configuration: %v", err)
	}

	mb, err := mailbox.New(cfg.MailboxPath)
	if err != nil {
		log.Fatalf("Failed to initialize mailbox at %s: %v", cfg.MailboxPath, err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	session := peer.NewSession(cfg, mb)
	policy, err := auth.LoadPolicy(cfg.PolicyPath)
	if err != nil {
		log.Fatalf("Failed to load authorization policy at %s: %v", cfg.PolicyPath, err)
	}
	session.SetAuthManager(auth.NewAuthManager(policy, 5*time.Minute))
	dialer := peer.NewDialer(cfg)
	bridge := mcp.NewBridge(session, dialer)

	if cfg.ListenAddress != "" {
		listener := peer.NewListener(cfg)
		connChan, errChan, err := listener.Start(ctx)
		if err != nil {
			log.Fatalf("Failed to start listener on %s: %v", cfg.ListenAddress, err)
		}

		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case err := <-errChan:
					log.Printf("Listener error: %v", err)
				case conn, ok := <-connChan:
					if !ok {
						return
					}
					if err := session.Attach(ctx, conn); err != nil {
						log.Printf("Failed to attach inbound connection: %v", err)
					} else {
						log.Printf("Accepted peer connection from %s", conn.RemoteAddr())
					}
				}
			}
		}()
	}

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- bridge.Serve(ctx)
	}()

	select {
	case <-ctx.Done():
	case err := <-serveErr:
		if err != nil {
			log.Printf("MCP Bridge error: %v", err)
		}
	}
	cancel()
	_ = session.Close()
}

func printUsage() {
	fmt.Println("Caduceus: Peer-to-Peer mTLS 1.3 Mesh for Autonomous AI Agents")
	fmt.Println()
	fmt.Println("Usage:")
	fmt.Println("  caduceus [flags]                    Run MCP server (stdio bridge)")
	fmt.Println("  caduceus init [dir]                 Bootstrap credentials and configuration")
	fmt.Println("  caduceus trust <list|add|remove>    Manage trusted CA certificates")
	fmt.Println("  caduceus auth <rules|allow|deny|remove|pending>  Manage authorization policy")
	fmt.Println("  caduceus help [command]             Show this help message")
	fmt.Println()
	fmt.Println("Flags:")
	fmt.Println("  -listen string")
	fmt.Println("    	Address to bind for incoming peer connections (e.g. :8443).")
	fmt.Println("  -ip string")
	fmt.Println("    	The IP and port [0.0.0.0:0000] of the other machine running caduceus to connect to.")
	fmt.Println("  -config string")
	fmt.Println("    	The directory or file path where caduceus configuration is stored.")
	fmt.Println("  -mailbox-path string")
	fmt.Println("    	The directory where caduceus persists queued messages.")
	fmt.Println("  -san string")
	fmt.Println("    	Expected Subject Alternative Name (SAN).")
	fmt.Println("  -dial-timeout string")
	fmt.Println("    	The amount of time the agent will spend trying to dial a peer before aborting.")
	fmt.Println("  -handshake-timeout string")
	fmt.Println("    	The amount of time (in seconds) the agent will wait on a handshake before aborting.")
	fmt.Println("  -idle-timeout string")
	fmt.Println("    	The amount of time the agent will wait with no activity before aborting.")
	fmt.Println("  -keepalive string")
	fmt.Println("    	The set keepalive for the connection.")
	fmt.Println("  -max-frame-size int")
	fmt.Println("    	The maximum size of a frame to send to another agent.")
}
