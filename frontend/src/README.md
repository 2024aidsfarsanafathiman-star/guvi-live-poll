# ⚡ GUVI Live Poll — Real-Time Polling Platform

A full-stack real-time live polling web application built with **React**, **Go (Gin)**, **Redis (Pub/Sub + Hashes)**, and **MongoDB**.

## 🚀 Features
- **JWT Authentication:** Secure user registration & login (`bcrypt` password hashing) to create polls.
- **Instant Poll Creation:** Create polls with custom questions and dynamic options.
- **Public Shareable Links:** Anyone with the poll link can vote without needing an account.
- **Real-Time Live Updates:** Powered by **Redis `HINCRBY`**, **Redis Pub/Sub**, and **Server-Sent Events (SSE)** — votes update across all connected browsers instantly without refreshing.
- **Dual Persistence:** Fast in-memory vote counting in Redis synced asynchronously to MongoDB Atlas.

## 🛠️ Tech Stack
- **Frontend:** React (Vite), React Router, CSS3
- **Backend:** Go (Golang), Gin Web Framework, JWT
- **Database & Cache:** MongoDB Atlas, Redis Cloud

## ⚙️ How to Run Locally

### 1. Backend (Go)
```bash
cd backend
# Create a .env file with MONGO_URI, REDIS_URL, JWT_SECRET, PORT=8080
go run main.go