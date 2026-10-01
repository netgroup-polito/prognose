FROM python:3.12-slim

WORKDIR /app

COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

COPY app.py .

EXPOSE 8000

# No --reload: this is the shape a receiver should be deployed in, and the suite starts it
# from an image rather than a bind mount.
CMD ["uvicorn", "app:app", "--host", "0.0.0.0", "--port", "8000"]
