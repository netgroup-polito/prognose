# Two stages. The first installs the dependencies with pip; the second copies only them and
# the code onto a distroless Python, which has no pip and no package manager and runs as a
# user without privileges. The debug variant adds a busybox shell, for about a megabyte, so
# `kubectl exec` still works. Both stages are Debian 12 with Python 3.11, so the compiled
# parts of the dependencies installed by the first work unchanged in the second.
FROM python:3.11-slim-bookworm AS dependencies

COPY requirements.txt .
RUN pip install --no-cache-dir --no-compile --target /packages -r requirements.txt

FROM gcr.io/distroless/python3-debian12:debug-nonroot

WORKDIR /app
COPY --from=dependencies /packages /app/packages
COPY provisioner/ ./provisioner/

# The packages are not writable by this user, so Python compiles them in memory at startup
# rather than trying to write bytecode next to them.
ENV PYTHONPATH=/app/packages PYTHONDONTWRITEBYTECODE=1 PORT=8080
EXPOSE 8080
ENTRYPOINT ["python3", "-m", "provisioner"]
