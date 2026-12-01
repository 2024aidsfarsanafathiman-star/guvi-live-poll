import { useState, useEffect } from 'react';
import { BrowserRouter, Routes, Route, Link, useNavigate, useParams } from 'react-router-dom';
import './App.css';

const API = 'http://localhost:8080/api';

function Navbar({ user, onLogout }) {
  return (
    <nav className="navbar">
      <Link to="/" className="brand">⚡ GUVI Live Poll</Link>
      <div className="nav-links">
        {user ? (
          <>
            <span style={{ color: '#94a3b8', fontSize: '0.9rem' }}>{user}</span>
            <Link to="/create" className="btn">Create Poll</Link>
            <button onClick={onLogout} className="btn btn-secondary">Logout</button>
          </>
        ) : (
          <Link to="/auth" className="btn">Login / Register</Link>
        )}
      </div>
    </nav>
  );
}

function AuthPage({ onAuth }) {
  const [isLogin, setIsLogin] = useState(true);
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const navigate = useNavigate();

  const handleSubmit = async (e) => {
    e.preventDefault();
    setError('');
    const endpoint = isLogin ? '/login' : '/register';
    try {
      const res = await fetch(`${API}${endpoint}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email, password }),
      });
      const data = await res.json();
      if (!res.ok) return setError(data.error || 'Authentication failed');
      localStorage.setItem('token', data.token);
      localStorage.setItem('email', data.email);
      onAuth(data.email);
      navigate('/create');
    } catch {
      setError('Server connection error');
    }
  };

  return (
    <div className="container">
      <div className="card">
        <h2>{isLogin ? 'Login to Create Polls' : 'Create an Account'}</h2>
        {error && <div className="error">{error}</div>}
        <form onSubmit={handleSubmit}>
          <div className="form-group">
            <label>Email</label>
            <input type="email" required value={email} onChange={(e) => setEmail(e.target.value)} placeholder="you@example.com" />
          </div>
          <div className="form-group">
            <label>Password</label>
            <input type="password" required value={password} onChange={(e) => setPassword(e.target.value)} placeholder="Min 4 characters" />
          </div>
          <button type="submit" className="btn" style={{ width: '100%' }}>
            {isLogin ? 'Login' : 'Register'}
          </button>
        </form>
        <p style={{ marginTop: '1rem', textAlign: 'center', color: '#94a3b8' }}>
          {isLogin ? "Don't have an account? " : 'Already have an account? '}
          <span
            onClick={() => { setIsLogin(!isLogin); setError(''); }}
            style={{ color: '#38bdf8', cursor: 'pointer', fontWeight: 600 }}
          >
            {isLogin ? 'Register' : 'Login'}
          </span>
        </p>
      </div>
    </div>
  );
}

function CreatePollPage() {
  const [question, setQuestion] = useState('');
  const [options, setOptions] = useState(['', '']);
  const [error, setError] = useState('');
  const navigate = useNavigate();

  const updateOption = (idx, val) => {
    const copy = [...options];
    copy[idx] = val;
    setOptions(copy);
  };

  const addOption = () => setOptions([...options, '']);
  const removeOption = (idx) => {
    if (options.length > 2) setOptions(options.filter((_, i) => i !== idx));
  };

  const handleSubmit = async (e) => {
    e.preventDefault();
    setError('');
    const token = localStorage.getItem('token');
    if (!token) return navigate('/auth');

    try {
      const res = await fetch(`${API}/polls`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Authorization: `Bearer ${token}`,
        },
        body: JSON.stringify({ question, options }),
      });
      const data = await res.json();
      if (!res.ok) return setError(data.error || 'Failed to create poll');
      navigate(`/poll/${data.id}`);
    } catch {
      setError('Server connection error');
    }
  };

  return (
    <div className="container">
      <div className="card">
        <h2>Create a Live Poll</h2>
        {error && <div className="error">{error}</div>}
        <form onSubmit={handleSubmit}>
          <div className="form-group">
            <label>Poll Question</label>
            <input
              type="text"
              required
              value={question}
              onChange={(e) => setQuestion(e.target.value)}
              placeholder="e.g., Which backend language do you prefer?"
            />
          </div>
          <div className="form-group">
            <label>Options</label>
            {options.map((opt, i) => (
              <div key={i} className="option-row">
                <input
                  type="text"
                  required
                  value={opt}
                  onChange={(e) => updateOption(i, e.target.value)}
                  placeholder={`Option ${i + 1}`}
                />
                {options.length > 2 && (
                  <button type="button" onClick={() => removeOption(i)} className="btn btn-danger">✕</button>
                )}
              </div>
            ))}
            <button type="button" onClick={addOption} className="btn btn-secondary" style={{ marginTop: '0.5rem' }}>
              + Add Option
            </button>
          </div>
          <button type="submit" className="btn" style={{ width: '100%', marginTop: '0.5rem' }}>
            Launch Live Poll
          </button>
        </form>
      </div>
    </div>
  );
}

function PollRoomPage() {
  const { id } = useParams();
  const [poll, setPoll] = useState(null);
  const [counts, setCounts] = useState([]);
  const [votedIdx, setVotedIdx] = useState(() => {
    const saved = localStorage.getItem(`voted_${id}`);
    return saved !== null ? Number(saved) : null;
  });
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    fetch(`${API}/polls/${id}`)
      .then((res) => res.json())
      .then((data) => {
        if (data.error) setError(data.error);
        else {
          setPoll(data);
          setCounts(data.counts || []);
        }
      })
      .catch(() => setError('Failed to load poll'));

    const evtSource = new EventSource(`${API}/polls/${id}/stream`);
    evtSource.onmessage = (event) => {
      try {
        const updatedCounts = JSON.parse(event.data);
        setCounts(updatedCounts);
      } catch (err) {
        console.error('Stream parse error:', err);
      }
    };

    return () => evtSource.close();
  }, [id]);

  const handleVote = async (idx) => {
    if (votedIdx !== null) return;
    setVotedIdx(idx);
    localStorage.setItem(`voted_${id}`, String(idx));

    try {
      const res = await fetch(`${API}/polls/${id}/vote`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ optionIndex: idx }),
      });
      const data = await res.json();
      if (res.ok && data.counts) setCounts(data.counts);
    } catch (err) {
      console.error('Vote error:', err);
    }
  };

  const copyShareLink = () => {
    navigator.clipboard.writeText(window.location.href);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  if (error) return <div className="container"><div className="card"><div className="error">{error}</div></div></div>;
  if (!poll) return <div className="container"><div className="card">Loading live poll...</div></div>;

  const totalVotes = counts.reduce((sum, c) => sum + c, 0);

  return (
    <div className="container">
      <div className="card">
        <span className="badge">● LIVE UPDATES ACTIVE</span>
        <h2>{poll.question}</h2>
        <p style={{ color: '#94a3b8', marginBottom: '1.25rem', fontSize: '0.9rem' }}>
          {votedIdx !== null ? 'You voted! Watching live results:' : 'Click an option below to cast your vote:'} • Total Votes: <strong>{totalVotes}</strong>
        </p>

        {poll.options.map((opt, idx) => {
          const count = counts[idx] || 0;
          const pct = totalVotes > 0 ? Math.round((count / totalVotes) * 100) : 0;
          return (
            <div
              key={idx}
              className={`poll-option ${votedIdx === idx ? 'voted' : ''}`}
              onClick={() => handleVote(idx)}
              style={{ cursor: votedIdx !== null ? 'default' : 'pointer' }}
            >
              <div className="progress-bar" style={{ width: `${pct}%` }} />
              <div className="option-content">
                <span>{opt} {votedIdx === idx && '✓'}</span>
                <span>{count} ({pct}%)</span>
              </div>
            </div>
          );
        })}

        <div className="share-box">
          <input type="text" readOnly value={window.location.href} style={{ marginTop: 0 }} />
          <button onClick={copyShareLink} className="btn">
            {copied ? 'Copied!' : 'Share Link'}
          </button>
        </div>
      </div>
    </div>
  );
}

function HomePage({ user }) {
  return (
    <div className="container">
      <div className="card" style={{ textAlign: 'center' }}>
        <h2>Real-Time Live Polling Platform</h2>
        <p style={{ color: '#94a3b8', marginBottom: '1.5rem', lineHeight: 1.6 }}>
          Create instant polls, share a public link, and watch votes update live across every connected browser in real time.
        </p>
        <Link to={user ? '/create' : '/auth'} className="btn">
          {user ? 'Create a New Poll' : 'Get Started — Login / Register'}
        </Link>
      </div>
    </div>
  );
}

export default function App() {
  const [user, setUser] = useState(() => localStorage.getItem('email'));

  const handleLogout = () => {
    localStorage.removeItem('token');
    localStorage.removeItem('email');
    setUser(null);
  };

  return (
    <BrowserRouter>
      <Navbar user={user} onLogout={handleLogout} />
      <Routes>
        <Route path="/" element={<HomePage user={user} />} />
        <Route path="/auth" element={<AuthPage onAuth={setUser} />} />
        <Route path="/create" element={<CreatePollPage />} />
        <Route path="/poll/:id" element={<PollRoomPage />} />
      </Routes>
    </BrowserRouter>
  );
}