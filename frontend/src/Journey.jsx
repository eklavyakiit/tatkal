import { ArrowDownUp, ArrowRight, ArrowRightLeft, CalendarDays, ChevronRight, Clock3, MapPin, Search, TrainFront, Ticket, Armchair } from 'lucide-react';
import { classes, displayDate, displayTime, stations } from './api';

export function JourneyForm({ query, setQuery, onSearch, loading }) {
  function set(field, value) {
    setQuery({ ...query, [field]: value });
  }
  return (
    <form className="journey-form" onSubmit={(event) => { event.preventDefault(); onSearch(query); }}>
      <div className="form-title"><span className="form-icon"><Ticket size={19} /></span><h2>Book a train ticket</h2><span className="quota">Tatkal quota</span></div>
      <div className="journey-fields">
        <label className="field"><span>From</span><div><MapPin /><select aria-label="From station" value={query.source} onChange={(event) => set('source', event.target.value)}>{Object.entries(stations).map(([code, label]) => <option key={code} value={code}>{label}</option>)}</select></div></label>
        <button className="swap" type="button" aria-label="Swap stations" onClick={() => setQuery({ ...query, source: query.destination, destination: query.source })}><ArrowRightLeft size={17} className="swap-wide" /><ArrowDownUp size={17} className="swap-narrow" /></button>
        <label className="field"><span>To</span><div><MapPin /><select aria-label="To station" value={query.destination} onChange={(event) => set('destination', event.target.value)}>{Object.entries(stations).map(([code, label]) => <option key={code} value={code}>{label}</option>)}</select></div></label>
        <label className="field"><span>Journey date</span><div><CalendarDays /><input type="date" required value={query.travel_date} onChange={(event) => set('travel_date', event.target.value)} /></div></label>
        <label className="field"><span>Travel class</span><div><Armchair /><select value={query.class} onChange={(event) => set('class', event.target.value)}><option value="">All classes</option>{Object.entries(classes).map(([code, name]) => <option value={code} key={code}>{name} ({code})</option>)}</select></div></label>
        <button className="button primary search-button" type="submit" disabled={loading}><Search size={17} />{loading ? 'Searching…' : 'Search trains'}</button>
      </div>
    </form>
  );
}

function groupTrains(results) {
  const trains = new Map();
  for (const row of results) {
    if (!trains.has(row.train_number)) trains.set(row.train_number, []);
    trains.get(row.train_number).push(row);
  }
  return [...trains.values()];
}

export function Results({ result, loading, onRefresh, onSelect }) {
  const trains = groupTrains(result.rows);
  const query = result.query;
  return (
    <section className="content-section" id="train-results" aria-busy={loading}>
      <div className="section-heading">
        <div><p className="eyebrow">Search results</p><h2>{stations[query.source]} <span className="heading-arrow">→</span> {stations[query.destination]}</h2><p>{displayDate(query.travel_date)} · {trains.length} {trains.length === 1 ? 'train' : 'trains'}</p></div>
        <button className="button secondary compact" type="button" onClick={onRefresh} disabled={loading}>{loading ? 'Refreshing…' : 'Refresh availability'}</button>
      </div>
      {!trains.length && <div className="empty"><TrainFront size={27} /><h3>No services found</h3><p>Try another date or class. The simulator has a limited demo timetable.</p></div>}
      {trains.map((rows) => (
        <article className="train-card" key={rows[0].train_number}>
          <div className="train-heading"><span className="form-icon"><TrainFront size={21} /></span><div><h3>{rows[0].train_name}</h3><p>Train {rows[0].train_number} · {stations[rows[0].source]} to {stations[rows[0].destination]}</p></div></div>
          <div className="class-grid">
            {rows.map((row) => {
              const available = row.booking_open && row.available_seats > 0;
              const future = Date.parse(row.opens_at) > Date.now();
              const status = !row.booking_open ? (future ? 'Booking opens ' + displayTime(row.opens_at) : 'Booking closed') : row.available_seats ? row.available_seats + ' available' : 'Sold out';
              return <button key={row.class} className="class-option" type="button" disabled={loading || !available} onClick={() => onSelect(row)}><span><strong>{classes[row.class] || row.class}</strong> <small>{row.class}</small><span className={available ? 'availability' : 'unavailable'}>{status}</span></span>{available && <ChevronRight size={18} />}</button>;
            })}
          </div>
        </article>
      ))}
    </section>
  );
}

export function PopularRoutes({ onRoute }) {
  return <section className="content-section">
    <div className="section-heading"><div><p className="eyebrow">Demo timetable</p><h2>Popular routes</h2></div></div>
    <div className="route-grid">
      {Object.entries(stations).map(([code, title]) => {
        const destination = code === 'DELHI' ? 'PATNA' : 'DELHI';
        return <button key={code} className="route-card" onClick={() => onRoute(code, destination)}><span className="route-icon"><TrainFront size={22} /></span><span><strong>{title} <ArrowRight size={14} /> {stations[destination]}</strong><small>Daily demo service</small></span><ChevronRight className="route-chevron" size={19} /></button>;
      })}
    </div>
  </section>;
}

export function BookingGuide() {
  return <aside className="guide" id="booking-guide"><Clock3 size={22} /><div><h3>How Tatkal booking works</h3><p>Search for a journey to see its booking window in IST. Select an available class, enter the passenger name, and confirm before the hold expires.</p></div></aside>;
}
