import { useEffect, useRef, useState } from 'react';
import { ArrowRight, CircleHelp, Clock3, LogOut, ShieldCheck, Ticket, TrainFront, UserRound } from 'lucide-react';
import { api, kolkataToday, readSession, writeSession } from './api';
import { BookingGuide, JourneyForm, PopularRoutes, Results } from './Journey';
import { AccountForm, BookingHistory, Dialog, HoldPanel, JourneySummary, Notice, PassengerForm, TicketReceipt } from './Account';

const sessionKey = 'tatkal.session';
const holdKey = 'tatkal.activeHold';
const loadLogin = () => {
  const login = readSession(sessionKey);
  return login && Date.parse(login.expires_at) > Date.now() ? login : null;
};

export default function App() {
  const [session, setSession] = useState(loadLogin);
  const [savedHold, setSavedHold] = useState(() => readSession(holdKey));
  const [query, setQuery] = useState(() => ({ source: 'DELHI', destination: 'PATNA', travel_date: kolkataToday(), class: '' }));
  const [result, setResult] = useState(null);
  const [searching, setSearching] = useState(false);
  const [searchError, setSearchError] = useState(null);
  const [page, setPage] = useState('search');
  const [bookings, setBookings] = useState([]);
  const [historyStatus, setHistoryStatus] = useState({ loading: false, error: null });
  const [modal, setModal] = useState(null);
  const [modalError, setModalError] = useState(null);
  const [busy, setBusy] = useState(false);
  const [register, setRegister] = useState(false);
  const [selection, setSelection] = useState(null);
  const [booking, setBooking] = useState(null);
  const searchRequest = useRef(null);
  const historyRequest = useRef(null);
  const pendingAction = useRef(false);
  const createAttempt = useRef(null);
  const resumeHistory = useRef(false);
  const activeHold = savedHold?.account === session?.account.id ? savedHold?.hold : null;

  useEffect(() => () => {
    searchRequest.current?.abort();
    historyRequest.current?.abort();
  }, []);

  function saveLogin(value) {
    setSession(value);
    writeSession(sessionKey, value);
  }

  function saveHold(hold) {
    const value = hold ? { account: session.account.id, hold } : null;
    setSavedHold(value);
    writeSession(holdKey, value);
  }

  function showAccount(next = 'signin') {
    setModalError(null);
    setRegister(false);
    resumeHistory.current = next === 'history';
    setModal('account');
  }

  function signOut() {
    historyRequest.current?.abort();
    saveLogin(null);
    setBookings([]);
    setSelection(null);
    setPage('search');
    setModal(null);
    setModalError(null);
  }

  async function search(input, scroll = true) {
    searchRequest.current?.abort();
    setSearchError(null);
    const criteria = { ...input };
    if (criteria.source === criteria.destination) {
      setSearching(false);
      setSearchError(new Error('Choose different departure and arrival stations.'));
      return;
    }
    const controller = new AbortController();
    searchRequest.current = controller;
    setSearching(true);
    try {
      const rows = await api('/trains/search?' + new URLSearchParams(criteria), { signal: controller.signal });
      if (controller.signal.aborted) return;
      setResult({ query: criteria, rows });
      if (scroll) requestAnimationFrame(() => document.getElementById('train-results')?.scrollIntoView({ behavior: 'smooth', block: 'start' }));
    } catch (error) {
      if (!controller.signal.aborted) setSearchError(error);
    } finally {
      if (!controller.signal.aborted) setSearching(false);
    }
  }

  function chooseRoute(source, destination) {
    const next = { ...query, source, destination };
    setQuery(next);
    search(next);
  }

  async function openHistory(login = session) {
    if (!login) {
      setSelection(null);
      showAccount('history');
      return;
    }
    setPage('history');
    setModal(null);
    window.scrollTo(0, 0);
    historyRequest.current?.abort();
    const controller = new AbortController();
    historyRequest.current = controller;
    setHistoryStatus({ loading: true, error: null });
    try {
      const items = await api('/bookings', { token: login.access_token, signal: controller.signal });
      if (!controller.signal.aborted) {
        setBookings(items);
        setHistoryStatus({ loading: false, error: null });
      }
    } catch (error) {
      if (controller.signal.aborted) return;
      if (error.status === 401) {
        signOut();
        showAccount('history');
        setModalError(new Error('Please sign in to view your bookings.'));
      } else {
        setHistoryStatus({ loading: false, error });
      }
    }
  }

  async function act(action, authenticated = true) {
    if (pendingAction.current) return;
    pendingAction.current = true;
    setBusy(true);
    setModalError(null);
    try {
      await action();
    } catch (error) {
      if (authenticated && error.status === 401) {
        saveLogin(null);
        setBookings([]);
        setPage('search');
        showAccount();
        setModalError(new Error('Your session expired. Sign in again to continue.'));
      } else {
        setModalError(error);
      }
    } finally {
      pendingAction.current = false;
      setBusy(false);
    }
  }

  function submitAccount(credentials) {
    act(async () => {
      if (register) await api('/auth/register', { method: 'POST', body: credentials });
      const login = await api('/auth/login', { method: 'POST', body: credentials });
      saveLogin(login);
      if (resumeHistory.current) {
        void openHistory(login);
      } else if (savedHold?.account === login.account.id && savedHold.hold) {
        setModal('hold');
      } else {
        setModal(selection ? 'passenger' : null);
      }
    }, false);
  }

  function selectTrain(row) {
    setSelection(row);
    setModalError(null);
    if (!session) {
      showAccount();
    } else if (activeHold?.status === 'HELD') {
      openHold();
    } else {
      if (activeHold) saveHold(null);
      setModal('passenger');
    }
  }

  function holdSeat(passengerName) {
    const body = {
      passenger_name: passengerName, train_number: selection.train_number, source: selection.source,
      destination: selection.destination, travel_date: selection.travel_date, class: selection.class,
    };
    const fingerprint = JSON.stringify([session.account.id, body]);
    if (createAttempt.current?.fingerprint !== fingerprint) {
      createAttempt.current = { fingerprint, key: crypto.randomUUID() };
    }
    act(async () => {
      const hold = await api('/holds', { method: 'POST', token: session.access_token, body, key: createAttempt.current.key });
      createAttempt.current = null;
      saveHold(hold);
      setSelection(null);
      setModal('hold');
      if (result) void search(result.query, false);
    });
  }

  function showReceipt(item) {
    saveHold(null);
    setBooking(item);
    setModal('receipt');
    if (result) void search(result.query, false);
  }

  function refreshHold() {
    return act(async () => {
      const token = session.access_token;
      try {
        const hold = await api('/holds/' + activeHold.id, { token });
        if (hold.status === 'CONFIRMED') {
          const item = await api('/bookings/' + hold.booking_id, { token });
          showReceipt(item);
        } else {
          saveHold(hold);
          if (hold.status !== 'HELD' && result) void search(result.query, false);
        }
      } catch (error) {
        if (error.status === 404) saveHold(null);
        throw error;
      }
    });
  }

  function openHold() {
    setModal('hold');
    refreshHold();
  }

  function confirmHold() {
    act(async () => {
      try {
        const item = await api('/holds/' + activeHold.id + '/confirm', {
          method: 'POST', token: session.access_token, key: 'confirm-hold-' + activeHold.id,
        });
        showReceipt(item);
      } catch (error) {
        if (error.status === 410) {
          saveHold({ ...activeHold, status: 'EXPIRED' });
          if (result) void search(result.query, false);
        }
        throw error;
      }
    });
  }

  function releaseHold() {
    act(async () => {
      const hold = await api('/holds/' + activeHold.id, { method: 'DELETE', token: session.access_token });
      saveHold(hold);
      if (result) void search(result.query, false);
    });
  }

  function closeModal() {
    if (modal === 'hold' && activeHold && activeHold.status !== 'HELD') {
      saveHold(null);
      if (selection) {
        setModal('passenger');
        setModalError(null);
        return;
      }
    }
    setModal(null);
    setSelection(null);
    setModalError(null);
  }

  function detail(id) {
    setBooking(null);
    setModal('detail');
    act(async () => setBooking(await api('/bookings/' + id, { token: session.access_token })));
  }

  function cancelBooking() {
    act(async () => {
      const item = await api('/bookings/' + booking.id, { method: 'DELETE', token: session.access_token });
      setBooking(item);
      setBookings((items) => items.map((old) => old.id === item.id ? item : old));
      setModal('detail');
      if (result) void search(result.query, false);
    });
  }

  function openGuide(event) {
    event.preventDefault();
    setPage('search');
    requestAnimationFrame(() => document.getElementById('booking-guide')?.scrollIntoView());
  }

  const titles = { account: register ? 'Create your account' : 'Sign in to Tatkal Rail', passenger: 'Passenger details', hold: 'Your seat hold', receipt: 'Your ticket', detail: 'Booking details', cancel: 'Cancel this booking?' };
  return <>
    <a className="skip-link" href="#main">Skip to main content</a>
    <div className="utility"><div className="container utility-inner"><span>Railway booking simulator</span><span><Clock3 size={13} /> Indian Standard Time</span></div></div>
    <header className="masthead"><div className="container masthead-inner">
      <button className="brand" onClick={() => { setPage('search'); window.scrollTo(0, 0); }}><span className="brand-icon"><TrainFront size={23} /></span><span><strong>Tatkal Rail</strong><small>TRAIN RESERVATIONS</small></span></button>
      <nav aria-label="Main navigation">
        <button className={page === 'search' ? 'nav-link current' : 'nav-link'} aria-current={page === 'search' ? 'page' : undefined} onClick={() => { setPage('search'); window.scrollTo(0, 0); }}>Book tickets</button>
        <button className={page === 'history' ? 'nav-link current' : 'nav-link'} aria-current={page === 'history' ? 'page' : undefined} onClick={() => openHistory()}><Ticket size={16} /> My bookings</button>
      </nav>
      <div className="header-actions">
        {activeHold && <button className="button secondary compact hold-link" onClick={openHold}><Clock3 size={16} /> Seat hold</button>}
        {session ? <button className="button secondary compact" onClick={signOut} title={session.account.email}><LogOut size={16} /> Sign out</button> : <button className="button primary compact" onClick={() => { setSelection(null); showAccount(); }}><UserRound size={16} /> Sign in</button>}
      </div>
    </div></header>
    <main id="main">
      {page === 'search' ? <>
        <section className="hero"><div className="container hero-copy"><p className="hero-label"><span></span> TATKAL RESERVATIONS</p><h1>Book your<br />train journey.</h1><p>Find trains, check seat availability, and reserve your Tatkal ticket.</p></div></section>
        <div className="container main-container">
          <JourneyForm query={query} setQuery={setQuery} onSearch={search} loading={searching} />
          <Notice error={searchError} />
          {searching && !result && <p className="loading" role="status">Checking seat availability…</p>}
          {result ? <Results result={result} loading={searching} onRefresh={() => search(result.query, false)} onSelect={selectTrain} /> : <PopularRoutes onRoute={chooseRoute} />}
          <BookingGuide />
        </div>
      </> : <div className="container main-container"><BookingHistory bookings={bookings} loading={historyStatus.loading} error={historyStatus.error} onRefresh={() => openHistory()} onOpen={detail} /></div>}
    </main>
    <footer><div className="container footer-inner"><span><ShieldCheck size={17} /> Tatkal Rail · Demo booking service</span><a href="#booking-guide" onClick={openGuide}><CircleHelp size={17} /> Booking guide <ArrowRight size={13} /></a></div></footer>

    {modal && <Dialog title={titles[modal]} busy={busy} onClose={closeModal}>
      {modal === 'account' && <AccountForm register={register} setRegister={(value) => { setRegister(value); setModalError(null); }} submit={submitAccount} busy={busy} error={modalError} />}
      {modal === 'passenger' && selection && <PassengerForm departure={selection} onHold={holdSeat} busy={busy} error={modalError} />}
      {modal === 'hold' && (activeHold ? <HoldPanel hold={activeHold} confirm={confirmHold} release={releaseHold} refresh={refreshHold} busy={busy} error={modalError} /> : <Notice error={modalError} />)}
      {modal === 'receipt' && <TicketReceipt booking={booking} onHistory={() => openHistory()} />}
      {modal === 'detail' && <div className="stack"><Notice error={modalError} />{busy && <p role="status">Loading booking…</p>}{booking && <><JourneySummary item={booking} /><p>Booking <strong>#{booking.id}</strong> · {booking.status === 'CONFIRMED' ? 'Confirmed' : 'Cancelled'}</p><p>Passenger <strong>{booking.passenger_name}</strong></p>{booking.status === 'CONFIRMED' && <button className="button secondary" disabled={busy} onClick={() => { setModalError(null); setModal('cancel'); }}>Cancel booking</button>}</>}</div>}
      {modal === 'cancel' && <div className="stack"><Notice error={modalError} /><p>Booking #{booking.id} will remain in your history and its seat will be released.</p><div className="action-row"><button className="button primary" disabled={busy} onClick={cancelBooking}>{busy ? 'Cancelling…' : 'Yes, cancel booking'}</button><button className="button secondary" disabled={busy} onClick={() => setModal('detail')}>Keep booking</button></div></div>}
    </Dialog>}
  </>;
}
