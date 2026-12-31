"""Offline bridge. The caller supplies verified Genesis blocks after any configured OCR."""
import argparse
import base64
from bisect import bisect_right
from io import BytesIO
import json
import os
from pathlib import Path
import re
import sys
import zipfile


def offline(event, args):
    if event in {"socket.connect", "socket.getaddrinfo"}:
        raise PermissionError("offline Docling worker")


sys.addaudithook(offline)
os.environ["TIKTOKEN_CACHE_DIR"] = str(Path(sys.prefix) / "vocab")
from docling_core.types.doc import DoclingDocument, DocItemLabel
from docling_core.transforms.chunker import HybridChunker
from docling_core.transforms.chunker.hierarchical_chunker import ChunkingSerializerProvider, ChunkingDocSerializer
from docling_core.transforms.chunker.tokenizer.base import BaseTokenizer
from docling_core.transforms.serializer.markdown import MarkdownTableSerializer, MarkdownParams


class LocalTokenizer(BaseTokenizer):
    limit: int
    encoder: object

    def count_tokens(self, text):
        return len(self.encoder(text))

    def get_tokenizer(self):
        return self.count_tokens

    def get_max_tokens(self):
        return self.limit


def tokenizer(path, limit):
    if path:
        from tokenizers import Tokenizer
        tok = Tokenizer.from_file(path)
        tok.no_truncation()
        tok.no_padding()
        return LocalTokenizer(limit=limit, encoder=lambda t: tok.encode(t, add_special_tokens=False).ids)
    import tiktoken
    return LocalTokenizer(limit=limit, encoder=tiktoken.get_encoding("cl100k_base").encode_ordinary)


class TableSerializer(ChunkingSerializerProvider):
    # Triplet serialization loses the row boundaries needed for repeated headers.
    def get_serializer(self, doc):
        return ChunkingDocSerializer(doc=doc, table_serializer=MarkdownTableSerializer(),
                                     params=MarkdownParams(compact_tables=True, image_placeholder="",
                                                           escape_underscores=False, escape_html=False))


def word_document(data):
    from docling.document_converter import DocumentConverter
    from docling.datamodel.base_models import DocumentStream, InputFormat

    stream = BytesIO(base64.b64decode(data, validate=True))
    with zipfile.ZipFile(stream) as archive:
        if len(archive.infolist()) > 4096 or sum(x.file_size for x in archive.infolist()) > 100 << 20:
            raise ValueError("oversized Word document")
    stream.seek(0)
    converter = DocumentConverter(allowed_formats=[InputFormat.DOCX])
    return converter.convert(DocumentStream(name="source.docx", stream=stream)).document


def word_anchors(doc, blocks):
    # A Word table may produce multiple chunks. The enclosing source span is shared,
    # never copied into multiple Genesis sections or used as a fabricated quote.
    offsets, pos = [], 0
    for b in blocks:
        offsets.append(pos)
        pos += len(b["text"])
    text = "".join(b["text"] for b in blocks)
    tables = iter(re.finditer(r"(?m)^- [^\n]*(?:\n- [^\n]*)*", text))
    spans, headings, ambiguous = {}, {}, set()
    cursor = 0
    table_depth = None
    for item, depth in doc.iterate_items():
        if table_depth is not None and depth > table_depth:
            spans[item.self_ref] = table_span
            continue
        table_depth = None
        label = item.label.value
        if label == "table":
            match = next(tables, None)
            if not match or match.start() < cursor:
                raise ValueError("cannot align table with source")
            start, end = match.span()
            table_depth = depth
        else:
            literal = (getattr(item, "text", "") or "").strip()
            if not literal:
                continue
            start = text.find(literal, cursor)
            if start < 0:
                # A field, footnote or list marker can have another spelling.
                ambiguous.add(max(1, bisect_right(offsets, cursor)))
                continue
            end = start + len(literal)
        cursor = end
        a, b = bisect_right(offsets, start), bisect_right(offsets, end - 1)
        spans[item.self_ref] = [a, b]
        if label == "table":
            table_span = [a, b]
        if label in ("title", "section_header"):
            headings[a] = literal
        elif (label in ("text", "paragraph") and not re.match(r"^(Tabela|Table) [0-9]", literal)
              and getattr(getattr(item, "formatting", None), "bold", False)):
            ambiguous.add(a)
    return spans, headings, ambiguous


def source_document(blocks):
    # Page text already incorporates the user's OCR decision, including blank pages.
    # Keep one stable reference per source block, even when the tokenizer splits it.
    doc = DoclingDocument(name="Genesis")
    spans, headings, ambiguous = {}, {}, set()
    parents = {}
    page = None
    for block in blocks:
        number, raw = block["id"], block["text"]
        text = raw.strip()
        if not text:
            continue
        header = re.match(r"^(#{1,6})[ \t]+([^\n]+)", text)
        # Short numbered titles at the top of a PDF page, including OCR text.
        first_line = text.splitlines()[0].strip()
        numbered = (block.get("page") and block["page"] != page and len(first_line) <= 120 and
                    re.fullmatch(r"\d{1,2}(?:\.\d{1,2})*\. [A-ZĄĆĘŁŃÓŚŹŻ].*[^.;:]", first_line))
        page = block.get("page")
        if header or numbered:
            level, title = (len(header[1]), header[2].strip()) if header else (1, first_line)
            parents = {n: v for n, v in parents.items() if n < level}
            node = doc.add_heading(text=title, level=level, parent=parents.get(max(parents, default=0)))
            parents[level] = node
            headings[number] = title
            spans[node.self_ref] = [number, number]
            text = text[header.end() if header else len(first_line):].strip()
        if text:
            node = doc.add_text(label=DocItemLabel.TEXT, text=text, parent=parents.get(max(parents, default=0)))
            spans[node.self_ref] = [number, number]
            if re.match(r"^\*\*[^*\n]+\*\*(?:\n|$)", text):
                ambiguous.add(number)
    return doc, spans, headings, ambiguous


def prepare(request):
    blocks = request["blocks"]
    doc, native = None, None
    if request.get("original"):
        native = word_document(request["original"])
        try:
            spans, headings, ambiguous = word_anchors(native, blocks)
            if spans:
                doc = native
        except ValueError:
            # If the two readers differ in the order of cells or fields, do not
            # guess offsets. Keep the native tree and chunk the literal source.
            pass
    if doc is None:
        doc, spans, headings, ambiguous = source_document(blocks)
    source = {"document": doc.export_to_dict(), "spans": spans, "headings": headings,
              "ambiguous": sorted(ambiguous)}
    if native is not None and doc is not native:
        source["native"] = native.export_to_dict()
    return source


def chunk(source, tok):
    doc = DoclingDocument.model_validate(source["document"])
    chunker = HybridChunker(tokenizer=tok, merge_peers=True, repeat_table_header=True,
                            omit_header_on_overflow=False, always_emit_headings=True,
                            serializer_provider=TableSerializer())
    result = []
    for part in chunker.chunk(dl_doc=doc):
        refs = [item.self_ref for item in part.meta.doc_items]
        spans = [source["spans"][ref] for ref in refs if ref in source["spans"]]
        if not spans:
            continue
        result.append(dict(text=part.text, headings=part.meta.headings or [], refs=refs,
                           first=min(a for a, _ in spans), last=max(b for _, b in spans),
                           tokens=tok.count_tokens(chunker.contextualize(chunk=part))))
    if not result:
        raise ValueError("no aligned Docling chunks")
    return result


def main():
    if len(sys.argv) > 1:
        parser = argparse.ArgumentParser(description="Re-chunk a local Genesis Docling document to stdout")
        parser.add_argument("--rechunk", required=True, type=Path)
        parser.add_argument("--limit", type=int, default=2048)
        parser.add_argument("--tokenizer", type=Path)
        args = parser.parse_args()
        if not 128 <= args.limit <= 65536:
            parser.error("limit must be 128..65536")
        source = json.loads(args.rechunk.read_bytes())
        json.dump(chunk(source, tokenizer(args.tokenizer, args.limit)), sys.stdout, ensure_ascii=False)
        return
    request = json.load(sys.stdin)
    source = request.get("cached") or prepare(request)
    chunks = chunk(source, tokenizer(request.get("tokenizer"), request["limit"]))
    json.dump(dict(cached=None if request.get("cached") else source, chunks=chunks), sys.stdout,
              ensure_ascii=False, separators=(",", ":"), allow_nan=False)


if __name__ == "__main__":
    try:
        main()
    except Exception as error:
        if len(sys.argv) > 1:
            raise
        # Do not expose paths, source text or service settings in the CLI error.
        json.dump({"error": type(error).__name__ + " during local conversion or tokenization"}, sys.stdout)
