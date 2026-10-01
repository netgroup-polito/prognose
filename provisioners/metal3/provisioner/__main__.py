"""python -m provisioner starts the service on PORT."""

import os

import uvicorn

if __name__ == "__main__":
    uvicorn.run("provisioner.app:build", factory=True, host="0.0.0.0",
                port=int(os.environ.get("PORT", "8080")), access_log=False)
