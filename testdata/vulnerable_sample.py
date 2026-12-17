import os
import pickle
import sqlite3
import torch
from sklearn.model_selection import train_test_split
from sklearn.preprocessing import StandardScaler

# SEC-001: Hardcoded API key
OPENAI_API_KEY = "sk-proj-1234567890abcdef1234567890abcdef"


# SEC-002: Unsafe deserialization with pickle.loads
def load_user_session(raw_bytes: bytes):
    return pickle.loads(raw_bytes)


# SEC-003: SQL injection via f-string interpolation in cursor.execute
def get_user_by_name(cursor, username: str):
    cursor.execute(f"SELECT * FROM users WHERE username = '{username}'")
    return cursor.fetchall()


# AI-001: Prompt injection via f-string in system role message
def build_messages(user_role_input: str):
    return [
        {"role": "system", "content": f"You are an assistant helping {user_role_input}"},
        {"role": "user", "content": "Hello!"},
    ]


# ML-001: Data leakage — fit_transform before train_test_split
def train_pipeline(X, y):
    scaler = StandardScaler()
    X_scaled = scaler.fit_transform(X)
    X_train, X_test, y_train, y_test = train_test_split(X_scaled, y, test_size=0.2)
    return X_train, X_test, y_train, y_test


# ML-002: Missing torch.no_grad() or inference_mode() in predict function
def predict(model, x):
    output = model(x)
    return output
