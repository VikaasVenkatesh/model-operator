"""Toy model server: pretends to serve whatever model MODEL_NAME names.

Stands in for a real inference server (Triton, TorchServe, llama.cpp, ...)
so the operator demo has something to deploy.
"""
import json
import os
import random
from http.server import BaseHTTPRequestHandler, HTTPServer

MODEL_NAME = os.environ.get("MODEL_NAME", "unknown-model")
PORT = int(os.environ.get("PORT", "8080"))


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        body = json.dumps({
            "model": MODEL_NAME,
            "pod": os.environ.get("HOSTNAME", "local"),
            "prediction": random.choice(["cat", "dog", "toaster"]),
            "confidence": round(random.uniform(0.5, 0.99), 3),
        }).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass


if __name__ == "__main__":
    print(f"serving model {MODEL_NAME!r} on :{PORT}", flush=True)
    HTTPServer(("", PORT), Handler).serve_forever()
