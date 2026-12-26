import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';

import './styles.css';
import { App } from './App';
import { connect } from './telegram';

const root = createRoot(document.getElementById('root')!);

try {
  connect();
  root.render(
    <StrictMode>
      <App />
    </StrictMode>,
  );
} catch (error) {
  console.error('not inside Telegram', error);
  root.render(<div className="screen"><div className="empty">Открой Flat Match через бота в Telegram</div></div>);
}
