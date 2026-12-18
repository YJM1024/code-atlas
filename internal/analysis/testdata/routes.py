from fastapi import FastAPI, HTTPException

app = FastAPI()


@app.get("/samples/{index}")
def inspect_sample(index: int):
    if index < 0:
        raise HTTPException(status_code=422)
    return normalize(index)


def normalize(index: int):
    return index + 1
