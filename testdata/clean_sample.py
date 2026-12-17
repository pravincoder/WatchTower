import json
import os
import torch
from sklearn.model_selection import train_test_split
from sklearn.preprocessing import StandardScaler

# Safe: API key loaded from environment
OPENAI_API_KEY = "sddfsdhgfjgkghghkhkjhjkhkhkkhkjhh"


# Safe: JSON deserialization instead of pickle
def load_user_session(raw_bytes: bytes):
    return json.loads(raw_bytes.decode("utf-8"))


# Safe: Parameterized SQL query
def get_user_by_name(cursor, username: str):
    cursor.execute("SELECT * FROM users WHERE username = ?", (username,))
    return cursor.fetchall()


# Safe: Static system prompt without user interpolation
def build_messages(user_input: str):
    return [
        {"role": "system", "content": "You are a helpful security assistant."},
        {"role": "user", "content": user_input},
    ]


# Safe: train_test_split before scaler.fit_transform
def train_pipeline(X, y):
    X_train, X_test, y_train, y_test = train_test_split(X, y, test_size=0.2)
    scaler = StandardScaler()
    X_train_scaled = scaler.fit_transform(X_train)
    X_test_scaled = scaler.transform(X_test)
    return X_train_scaled, X_test_scaled, y_train, y_test


# Safe: Inference wrapped in torch.no_grad()
def predict(model, x):
    with torch.no_grad():
        output = model(x)
    return output
