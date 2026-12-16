FROM python:3.12-slim
WORKDIR /service
ENV PYTHONDONTWRITEBYTECODE=1 TOKENIZERS_PARALLELISM=false
RUN pip install --no-cache-dir numpy==2.2.6 tokenizers==0.21.4 onnxruntime==1.22.1
COPY fetch.py .
RUN python fetch.py bge-m3
USER 65534:65534
ENTRYPOINT ["python", "/bench/compare.py"]
