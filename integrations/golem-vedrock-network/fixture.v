module main

import os
import server
import server.network

// Copy this fixture into the pinned Vedrock checkout before building.
// The listener is restricted to loopback and its identity is stored in the
// isolated working directory supplied by the test.
fn main() {
	if os.args.len != 2 {
		eprintln('expected a signalling port')
		exit(2)
	}
	port := os.args[1].int()
	if port < 1024 || port > 65535 {
		eprintln('invalid signalling port')
		exit(2)
	}
	mut srv := server.new(
		listeners: [network.nethernet(address: '127.0.0.1', port: port)]
		media_port: 0
		login: network.LoginConfig{allow_unverified: true}
	) or {
		eprintln('vedrock fixture: ${err}')
		exit(1)
	}
	spawn fn [mut srv] () {
		_ := os.get_line()
		srv.close()
	}()
	println('VEDROCK_FIXTURE_READY')
	flush_stdout()
	srv.run()
}
