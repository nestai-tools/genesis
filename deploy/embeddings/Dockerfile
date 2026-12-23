FROM python:3.12-slim
WORKDIR /service
ENV PYTHONDONTWRITEBYTECODE=1 TOKENIZERS_PARALLELISM=false
RUN pip install --no-cache-dir numpy==2.2.6 tokenizers==0.21.4 onnxruntime==1.22.1
COPY fetch.py .
RUN python fetch.py
# The CLI extracts embedded assets with mode 0600. The runtime user needs
# read access inside the image, independently of the host's file mode.
COPY --chmod=0444 service.py .
USER 65534:65534
CMD ["python", "service.py"]
