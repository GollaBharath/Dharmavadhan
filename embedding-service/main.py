#!/usr/bin/env python3
"""
IndicBERT Embedding Service — Phase 1 dependency, Phase 3 component.

Wraps ai4bharat/indic-bert for semantic embedding of sacred text queries.
Loads model ONCE at startup, keeps in memory (as per RAM awareness rules).

Run: uvicorn main:app --host 0.0.0.0 --port 8001
"""

from fastapi import FastAPI, HTTPException
from pydantic import BaseModel
from transformers import AlbertTokenizer, AlbertModel
import torch
import numpy as np
import logging
import time
import os

logging.basicConfig(level=logging.INFO)
logger = logging.getLogger(__name__)

app = FastAPI(title="DharmaAI Embedding Service", version="1.0.0")

MODEL_NAME = "ai4bharat/indic-bert"
HF_TOKEN = os.getenv("HF_TOKEN", "")

# ---------------------------------------------------------------------------
# Load model at startup — ONCE, kept in memory (per RAM awareness rules)
# IndicBERT is an ALBERT-based model (uses AlbertTokenizer + AlbertModel)
# ---------------------------------------------------------------------------

logger.info(f"Loading IndicBERT model: {MODEL_NAME}")
logger.info("(First run downloads ~135MB — subsequent runs load from cache)")

tokenizer = AlbertTokenizer.from_pretrained(MODEL_NAME, token=HF_TOKEN or None)
model = AlbertModel.from_pretrained(MODEL_NAME, token=HF_TOKEN or None)
model.eval()

# Optional: move to GPU if available
DEVICE = "cuda" if torch.cuda.is_available() else "cpu"
model = model.to(DEVICE)
logger.info(f"Model loaded on device: {DEVICE}")

STARTUP_TIME = time.time()


# ---------------------------------------------------------------------------
# Inference
# ---------------------------------------------------------------------------

def get_embedding(text: str) -> list[float]:
    """
    Compute mean-pooled embedding from IndicBERT.
    Returns a 768-dimensional float vector.
    """
    inputs = tokenizer(
        text,
        return_tensors="pt",
        truncation=True,
        max_length=512,
        padding=True,
    )
    inputs = {k: v.to(DEVICE) for k, v in inputs.items()}

    with torch.no_grad():
        outputs = model(**inputs)

    # Mean pooling over all token embeddings (excluding padding)
    attention_mask = inputs["attention_mask"]
    token_embeddings = outputs.last_hidden_state  # (batch, seq, hidden)
    input_mask_expanded = attention_mask.unsqueeze(-1).expand(token_embeddings.size()).float()
    embeddings = torch.sum(token_embeddings * input_mask_expanded, 1)
    embeddings = embeddings / torch.clamp(input_mask_expanded.sum(1), min=1e-9)

    vec = embeddings.squeeze().cpu().numpy()
    return vec.tolist()


# ---------------------------------------------------------------------------
# API
# ---------------------------------------------------------------------------

class EmbedRequest(BaseModel):
    text: str


class EmbedResponse(BaseModel):
    embedding: list[float]
    model: str
    dimensions: int


class BatchEmbedRequest(BaseModel):
    texts: list[str]


class BatchEmbedResponse(BaseModel):
    embeddings: list[list[float]]
    model: str
    dimensions: int


@app.get("/health")
def health() -> dict:
    uptime = int(time.time() - STARTUP_TIME)
    return {
        "status": "ok",
        "model": MODEL_NAME,
        "device": DEVICE,
        "uptime_seconds": uptime,
    }


@app.post("/embed", response_model=EmbedResponse)
def embed(request: EmbedRequest) -> EmbedResponse:
    """Embed a single text string."""
    if not request.text or not request.text.strip():
        raise HTTPException(status_code=422, detail="Text cannot be empty")
    if len(request.text) > 10000:
        raise HTTPException(status_code=422, detail="Text too long (max 10000 chars)")
    try:
        vec = get_embedding(request.text)
        return EmbedResponse(embedding=vec, model=MODEL_NAME, dimensions=len(vec))
    except Exception as e:
        logger.error(f"Embedding error: {e}")
        raise HTTPException(status_code=500, detail=f"Embedding failed: {str(e)}")


@app.post("/embed/batch", response_model=BatchEmbedResponse)
def embed_batch(request: BatchEmbedRequest) -> BatchEmbedResponse:
    """Embed multiple texts. Max 32 texts per batch."""
    if not request.texts:
        raise HTTPException(status_code=422, detail="texts list cannot be empty")
    if len(request.texts) > 32:
        raise HTTPException(status_code=422, detail="Max batch size is 32")
    try:
        embeddings = [get_embedding(t) for t in request.texts]
        return BatchEmbedResponse(embeddings=embeddings, model=MODEL_NAME, dimensions=len(embeddings[0]))
    except Exception as e:
        logger.error(f"Batch embedding error: {e}")
        raise HTTPException(status_code=500, detail=f"Batch embedding failed: {str(e)}")


if __name__ == "__main__":
    import uvicorn
    port = int(os.getenv("PORT", "8001"))
    uvicorn.run(app, host="0.0.0.0", port=port)
