# A tiny shop with a bug for students to find. Its visit counter lives only in memory,
# so a fork that shows the same number proves that memory was copied, not just files.
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
visits = 0
cart = []


class Shop(BaseHTTPRequestHandler):
    def do_GET(self):
        global visits
        visits += 1
        if self.path == "/add":
            cart.append(500)
        if self.path == "/average":
            self.reply({"average": sum(cart) / len(cart)})  # BUG: fails on an empty cart
        else:
            self.reply({"visits": visits, "cart": cart})

    def reply(self, body):
        data = json.dumps(body).encode() + b"\n"
        self.send_response(200)
        self.end_headers()
        self.wfile.write(data)


if __name__ == "__main__":
    ThreadingHTTPServer(("127.0.0.1", 8000), Shop).serve_forever()
