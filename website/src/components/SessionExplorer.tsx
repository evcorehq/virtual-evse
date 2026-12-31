// SPDX-License-Identifier: MIT

import {useState, type ReactNode} from 'react';
import {sessions, type Message} from './data';
import styles from './SessionExplorer.module.css';

const STEPS: Record<string, {title: string; you: string; everest: string}> = {
  boot: {
    title: 'station start',
    you: 'The station gets power',
    everest: 'EVerest boots, connects and reports its connectors.',
  },
  'plug-in': {
    title: 'plug-in',
    you: 'A car connects the cable',
    everest: 'The control pilot changes, so the connector is no longer free.',
  },
  token: {
    title: 'token',
    you: 'The driver shows a card',
    everest: 'EVerest asks the CSMS about the card, and starts the transaction.',
  },
  wait: {
    title: 'wait 5m',
    you: 'The car charges',
    everest: 'The relays close, and a meter value goes out every 10 seconds.',
  },
  unplug: {
    title: 'unplug',
    you: 'The car leaves',
    everest: 'The transaction ends with a reason, and the connector is free again.',
  },
};

const seconds = (ms: number) => `${(ms / 1000).toFixed(2)} s`;

function Row({message}: {message: Message}): ReactNode {
  const {ms, sent, action, request, payload} = message;
  return (
    <details>
      <summary>
        <span className={styles.time}>{seconds(ms)}</span>
        <span
          className={sent ? styles.sent : styles.received}
          aria-label={sent ? 'from the station' : 'from the CSMS'}
        >
          {sent ? '>' : '<'}
        </span>
        <span>
          {action}
          {request ? '' : ' answer'}
        </span>
        <span className={styles.short}>{JSON.stringify(payload)}</span>
      </summary>
      <pre className={styles.payload}>{JSON.stringify(payload, null, 2)}</pre>
    </details>
  );
}

/** One recorded session for each OCPP version, step by step. */
export default function SessionExplorer(): ReactNode {
  const [version, setVersion] = useState('1.6');
  const [name, setName] = useState('token');
  const steps = sessions.find((session) => session.version === version)?.steps ?? [];
  const messages = steps.find((step) => step.name === name)?.messages ?? [];

  return (
    <div className={styles.explorer}>
      <div className={styles.versions} role="group" aria-label="OCPP version">
        <span>OCPP</span>
        {sessions.map((session) => (
          <button
            key={session.version}
            type="button"
            aria-pressed={session.version === version}
            onClick={() => setVersion(session.version)}
          >
            {session.version}
          </button>
        ))}
      </div>
      <div className={styles.body}>
        <ol className={styles.steps}>
          {steps.map((step) => (
            <li key={step.name}>
              <button
                type="button"
                aria-pressed={step.name === name}
                onClick={() => setName(step.name)}
              >
                <strong>{STEPS[step.name].title}</strong>
                <small>{STEPS[step.name].you}</small>
              </button>
            </li>
          ))}
        </ol>
        <div className={styles.messages} aria-live="polite">
          <p>{STEPS[name].everest}</p>
          {messages.map((message) => (
            <Row key={`${version} ${message.ms} ${message.action} ${message.sent}`} message={message} />
          ))}
        </div>
      </div>
    </div>
  );
}
