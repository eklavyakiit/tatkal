import { useEffect, useRef, useState } from 'react';
import { AlertCircle, ArrowRight, CheckCircle2, Clock3, Ticket, X } from 'lucide-react';
import { classes, displayDate, stations } from './api';

export function Notice({ error }) {
  if (!error) return null;
  return <div className="notice" role="alert"><AlertCircle size={18} /><span>{error.message || error}{error.requestId && <small>Request ID {error.requestId}</small>}</span></div>;
}

export function Dialog({ title, children, onClose, busy }) {
  const element = useRef(null);
  useEffect(() => {
    const dialog = element.current;
    dialog.showModal();
    return () => dialog.close();
  }, []);
  return <dialog ref={element} aria-labelledby="dialog-title" onCancel={(event) => { event.preventDefault(); if (!busy) onClose(); }}>
    <div className="dialog-heading"><h2 id="dialog-title">{title}</h2><button type="button" className="icon-button" aria-label="Close dialog" disabled={busy} onClick={onClose}><X size={21} /></button></div>
    {children}
  </dialog>;
}

export function AccountForm({ register, setRegister, submit, busy, error, prefill }) {
  const [email, setEmail] = useState(prefill || '');
  const [password, setPassword] = useState('');
  return <form className="stack" onSubmit={(event) => { event.preventDefault(); submit({ email, password }); }}>
    <Notice error={error} />
    <label className="stack-field">Email address<input autoComplete="email" type="email" required maxLength={254} value={email} onChange={(event) => setEmail(event.target.value)} /></label>
    <label className="stack-field">Password<input autoComplete={register ? 'new-password' : 'current-password'} type="password" required minLength={register ? 12 : undefined} maxLength={128} value={password} onChange={(event) => setPassword(event.target.value)} /></label>
    {register && <p className="muted">Use at least 12 characters.</p>}
    <button className="button primary" disabled={busy} type="submit">{busy ? 'Please wait…' : register ? 'Create account' : 'Sign in'} <ArrowRight size={17} /></button>
    <button className="text-button" disabled={busy} type="button" onClick={() => { setPassword(''); setRegister(!register); }}>{register ? 'Already registered? Sign in' : 'New here? Create an account'}</button>
  </form>;
}

export function JourneySummary({ item }) {
  return <div className="trip-summary"><Ticket size={21} /><div><strong>{stations[item.source]} → {stations[item.destination]}</strong><span>Train {item.train_number} · {classes[item.class]} · {displayDate(item.travel_date)}</span></div></div>;
}

export function PassengerForm({ departure, onHold, busy, error }) {
  const [name, setName] = useState('');
  return <form className="stack" onSubmit={(event) => { event.preventDefault(); onHold(name.trim()); }}>
    <JourneySummary item={departure} /><Notice error={error} />
    <label className="stack-field">Passenger name<input autoComplete="name" required maxLength={120} value={name} onChange={(event) => setName(event.target.value)} /></label>
    <button className="button primary" disabled={busy || !name.trim()} type="submit">{busy ? 'Holding seat…' : 'Hold one seat'}</button>
  </form>;
}

export function HoldPanel({ hold, confirm, release, refresh, busy, error }) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 500);
    return () => window.clearInterval(timer);
  }, []);
  const seconds = Math.max(0, Math.ceil((Date.parse(hold.expires_at) - now) / 1000));
  const remaining = Math.floor(seconds / 60) + ':' + String(seconds % 60).padStart(2, '0');
  const status = hold.status === 'HELD' && !seconds ? 'EXPIRED' : hold.status;
  return <div className="stack">
    <JourneySummary item={hold} /><Notice error={error} />
    <p>Passenger <strong>{hold.passenger_name}</strong></p>
    {status === 'HELD' ? <div className="countdown"><Clock3 size={20} /><span>Time to confirm</span><strong aria-label={seconds + ' seconds remaining'}>{remaining}</strong></div> : <p className="countdown"><Clock3 size={20} />Hold {status.toLowerCase()}</p>}
    {hold.status === 'HELD' && <div className="action-row"><button className="button primary" disabled={busy || !!hold.checking} onClick={confirm}>{busy ? 'Please wait…' : status === 'EXPIRED' ? 'Check confirmation' : 'Confirm ticket'}</button><button className="button secondary" disabled={busy || !!hold.checking} onClick={release}>Release seat</button></div>}
    {(error || hold.checking) && <button className="text-button" disabled={busy || !!hold.checking} onClick={refresh}>{hold.checking ? 'Checking hold…' : 'Refresh hold status'}</button>}
  </div>;
}

export function TicketReceipt({ booking, onHistory }) {
  return <div className="stack"><div className="receipt-check"><CheckCircle2 size={28} /><div><strong>{booking.status === 'CONFIRMED' ? 'Booking confirmed' : 'Booking cancelled'}</strong><span>Booking #{booking.id}</span></div></div><JourneySummary item={booking} /><p>Passenger <strong>{booking.passenger_name}</strong></p><button className="button primary" onClick={onHistory}>View my bookings <ArrowRight size={17} /></button></div>;
}

export function BookingHistory({ bookings, loading, onRefresh, onOpen, error }) {
  return <section className="content-section history">
    <div className="section-heading"><div><p className="eyebrow">Your account</p><h2>My bookings</h2></div><button className="button secondary compact" onClick={onRefresh} disabled={loading}>Refresh</button></div>
    <Notice error={error} />
    {loading && <p role="status">Loading bookings…</p>}
    {!loading && !error && bookings.length === 0 && <div className="empty"><Ticket size={30} /><h3>No bookings yet</h3><p>Your confirmed and cancelled tickets will appear here.</p></div>}
    {bookings.map((booking) => <button className="history-item" key={booking.id} onClick={() => onOpen(booking.id)}><JourneySummary item={booking} /><span><span className={'booking-status ' + booking.status.toLowerCase()}>{booking.status === 'CONFIRMED' ? 'Confirmed' : 'Cancelled'}</span><small>Booking #{booking.id}</small></span><ArrowRight size={18} /></button>)}
  </section>;
}
