"""Loopback-only UI fixture with a test address, no real VPN or account."""
from http.server import BaseHTTPRequestHandler,HTTPServer
import base64

class Demo(BaseHTTPRequestHandler):
    def do_GET(self):
        data=base64.b64encode(b"vless://11111111-2222-4333-8444-555555555555@127.0.0.1:41413?type=tcp&security=none#Demo")
        self.send_response(200)
        self.send_header("Content-Type","text/plain")
        self.send_header("profile-title","UI-Test")
        self.send_header("Content-Length",str(len(data)))
        self.end_headers()
        self.wfile.write(data)
        open("imported.ok","w").write("ok")

HTTPServer(("127.0.0.1",39733),Demo).serve_forever()
