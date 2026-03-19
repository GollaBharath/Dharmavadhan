# Data Pipeline — Sacred Texts Corpus

## Goal
Produce a clean, structured, tagged dataset of ~5,000–8,000 chunks
loaded into Qdrant, ready for semantic retrieval.

---

## Step 1 — Download Sources

### Bhagavad Gita (START HERE — easiest, highest quality)
Best dataset: https://www.kaggle.com/datasets/hansrajk/bhagavad-gita
- 700 verses
- Has: chapter, verse, Sanskrit, transliteration, word meanings, English translation
- Format: CSV — ready to use

Alternative if Kaggle is unavailable:
- https://raw.githubusercontent.com/paramsingh/bhagavad-gita-api/master/data/gita.json

### Ramayana
- Valmiki Ramayana, Ralph Griffith translation
- Download all books from: https://www.sacred-texts.com/hin/rama/index.htm
- Write a scraper or use wget to download HTML pages, then parse
- Focus on: Ayodhya Kanda, Aranya Kanda, Yuddha Kanda (most wisdom content)

### Mahabharata
- Kisari Mohan Ganguli translation (public domain, complete)
- https://www.sacred-texts.com/hin/maha/index.htm
- This is LARGE — only process these specific books:
  - Shanti Parva (Book 12) — dharma, governance, wisdom
  - Vana Parva (Book 3) — stories and teachings
  - Udyoga Parva (Book 5) — diplomacy, conflict resolution
  - Anushasana Parva (Book 13) — ethical teachings

---

## Step 2 — Cleaning Rules

Apply these to ALL sources:
- Remove HTML tags, headers, footers, page numbers
- Fix Unicode encoding (especially Devanagari)
- Normalize whitespace
- Remove footnotes that are purely academic
- Remove verse numbers that are embedded in text (keep them as metadata fields)
- Flag and skip verses that are purely names/genealogy with no wisdom content

---

## Step 3 — Chunking Strategy

### For the Gita
One chunk = one verse. The dataset is already at this granularity.
Each chunk must have: id, source, chapter, verse, sanskrit, transliteration, english, themes, context

### For Ramayana and Mahabharata
These don't have neat verse-by-verse translations.
Chunk strategy:
- Split into paragraphs
- Merge paragraphs until chunk is 150–300 words
- Each chunk must contain a complete thought/teaching (don't split mid-story)
- Generate a summary sentence for each chunk (use Sarvam API or simple extraction)

### Chunk IDs
Use this format:
- Gita: `gita-{chapter}-{verse}` e.g. `gita-2-47`
- Ramayana: `ramayana-{kanda}-{chunk_number}` e.g. `ramayana-ayodhya-42`
- Mahabharata: `mahabharata-{parva}-{chunk_number}` e.g. `mahabharata-shanti-17`

---

## Step 4 — Auto-Tagging

Use keyword matching + simple rules to assign theme tags.
Don't overthink this — even rough tags improve retrieval significantly.

```python
THEME_KEYWORDS = {
    "duty": ["duty", "dharma", "obligation", "responsibility", "role", "calling"],
    "karma": ["karma", "action", "deeds", "consequence", "reap", "sow"],
    "detachment": ["detachment", "fruits", "attachment", "desire", "renunciation", "letting go"],
    "grief": ["grief", "sorrow", "loss", "mourning", "lament", "weep", "tears"],
    "death": ["death", "die", "mortal", "immortal", "soul", "atman", "rebirth"],
    "anger": ["anger", "wrath", "fury", "rage", "temper"],
    "ego": ["ego", "pride", "arrogance", "vanity", "humble", "humility"],
    "love": ["love", "devotion", "bhakti", "compassion", "kindness"],
    "fear": ["fear", "courage", "brave", "strength", "cowardice"],
    "purpose": ["purpose", "meaning", "path", "dharma", "mission", "calling"],
    "family": ["family", "father", "mother", "son", "daughter", "brother", "sister"],
    "forgiveness": ["forgive", "mercy", "pardon", "compassion", "reconcile"],
    "wealth": ["wealth", "money", "gold", "riches", "poverty", "greed"],
    "peace": ["peace", "calm", "stillness", "moksha", "liberation", "equanimity"],
    "truth": ["truth", "knowledge", "wisdom", "discernment", "ignorance", "maya"],
    "faith": ["faith", "trust", "surrender", "God", "divine", "Lord", "Krishna", "Rama"],
}
```

---

## Step 5 — Qdrant Collection Setup

```python
from qdrant_client import QdrantClient
from qdrant_client.models import Distance, VectorParams, PayloadSchemaType

client = QdrantClient(url="http://localhost:6333")

client.create_collection(
    collection_name="sacred_texts",
    vectors_config=VectorParams(
        size=768,  # IndicBERT output dimension
        distance=Distance.COSINE
    )
)

# Create payload index for filtering
client.create_payload_index("sacred_texts", "source", PayloadSchemaType.KEYWORD)
client.create_payload_index("sacred_texts", "themes", PayloadSchemaType.KEYWORD)
```

---

## Step 6 — IndicBERT Embedding Setup

```python
# embedding-service/main.py
from fastapi import FastAPI
from transformers import AutoTokenizer, AutoModel
import torch
import numpy as np

app = FastAPI()

MODEL_NAME = "ai4bharat/indic-bert"
tokenizer = AutoTokenizer.from_pretrained(MODEL_NAME)
model = AutoModel.from_pretrained(MODEL_NAME)
model.eval()

def get_embedding(text: str) -> list[float]:
    inputs = tokenizer(text, return_tensors="pt", truncation=True, max_length=512, padding=True)
    with torch.no_grad():
        outputs = model(**inputs)
    # Mean pooling over token embeddings
    embeddings = outputs.last_hidden_state.mean(dim=1).squeeze().numpy()
    return embeddings.tolist()

@app.post("/embed")
def embed(request: dict):
    return {"embedding": get_embedding(request["text"])}

@app.get("/health")
def health():
    return {"status": "ok"}
```

Install: `pip install fastapi uvicorn transformers torch ai4bharat-indicnlp`
Run: `uvicorn main:app --host 0.0.0.0 --port 8001`

Note: First run downloads IndicBERT (~500MB). Subsequent runs load from cache.

---

## Step 7 — Test Queries for Checkpoint 1

These 20 queries should return relevant verses.
If relevance is poor, revisit chunk quality and theme tags before proceeding.

```python
TEST_QUERIES = [
    # Stress / Work
    "I am stressed about my job and don't know what to do",
    "I work so hard but don't get recognition",
    "Should I quit my job to follow my passion",
    
    # Grief / Loss
    "My loved one has passed away and I am grieving",
    "How do I deal with the death of someone I love",
    
    # Relationships
    "My family is fighting and I don't know how to help",
    "Someone I trusted has betrayed me",
    "How do I forgive someone who hurt me deeply",
    
    # Purpose / Identity  
    "I feel lost and don't know my purpose in life",
    "What is the meaning of life according to Hindu texts",
    "I feel like I have no direction",
    
    # Emotions
    "I feel very angry and can't control it",
    "I am jealous of others' success",
    "I feel like giving up",
    "I am very scared about the future",
    
    # Moral dilemmas
    "How do I deal with an unfair situation",
    "Is it okay to lie to protect someone I love",
    "How should I treat my enemies",
    
    # Spiritual
    "How do I find inner peace",
    "What happens after death according to the Gita",
]
```

---

## Expected Output After Phase 1

```
data-pipeline/
  ├── raw/
  │   ├── gita.csv
  │   ├── ramayana_raw.json
  │   └── mahabharata_raw.json
  ├── processed/
  │   ├── gita_chunks.json        (~700 chunks)
  │   ├── ramayana_chunks.json    (~1500 chunks)
  │   └── mahabharata_chunks.json (~2000 chunks)
  ├── clean.py
  ├── chunk.py
  ├── tag.py
  ├── embed_and_load.py
  └── test_retrieval.py
```

Total expected chunks in Qdrant: ~4,200
