// SPDX-License-Identifier: MIT

import type {ReactNode} from 'react';
import Link from '@docusaurus/Link';
import Layout from '@theme/Layout';
import Architecture from '../components/Architecture';
import {AnswersChart, CarsChart, OfflineChart} from '../components/Charts';
import {Recording, Screen, Window} from '../components/Media';
import SessionExplorer from '../components/SessionExplorer';
import {release, REPO} from '../components/data';
import styles from './index.module.css';

function Section({kicker, title, lede, alt = false, children}: {
  kicker: string;
  title: string;
  lede: ReactNode;
  alt?: boolean;
  children: ReactNode;
}): ReactNode {
  return (
    <section className={`${styles.section} ${alt ? styles.alt : ''}`}>
      <div className={styles.inner}>
        <p className={styles.kicker}>{kicker}</p>
        <h2 className={styles.sectionTitle}>{title}</h2>
        <p className={styles.lede}>{lede}</p>
        {children}
      </div>
    </section>
  );
}

function Terminal({title, children}: {title: string; children: string}): ReactNode {
  return (
    <Window title={title}>
      <pre className={styles.code}>{children}</pre>
    </Window>
  );
}

function Hero(): ReactNode {
  return (
    <header className={styles.hero}>
      <div className={styles.heroInner}>
        <span className={styles.eyebrow}>OCPP 1.6J · 2.0.1 · 2.1</span>
        <h1 className={styles.title}>
          Real charging stations for your CSMS, <span>without the hardware.</span>
        </h1>
        <p className={styles.subtitle}>
          virtual-evse runs EVerest, the open-source software of real chargers, with a
          simulated car, cable and card reader. You plug in a car. Your CSMS gets the OCPP
          messages that a real station sends. Drive it on the screen, or with commands that
          your scripts and your AI agent can run too.
        </p>
        <div className={styles.ctas}>
          <Link className={styles.primary} to="/docs/getting-started">
            Charge your first car
          </Link>
          <Link className={styles.ghost} to="/docs/how-it-works">
            How it works
          </Link>
          <Link className={styles.ghost} to={REPO}>
            Source on GitHub
          </Link>
        </div>
        <Recording
          first
          name="tour"
          title="vevse tui --config examples/car-park.yml"
          alt="A fleet of 12 stations starts. The recording shows the answers of the CSMS, cuts the network of one station and brings it back, unplugs the car of another one, and filters the stations by OCPP version."
          caption="Twelve stations and three OCPP versions, against a real CSMS. One loses its network and comes back."
        />
      </div>
    </header>
  );
}

const NUMBERS = [
  {value: '1,200 of 1,200', text: 'charging sessions completed in the last measured load run'},
  {value: '100', text: 'stations on one machine with 4 CPUs and 16 GB'},
  {value: '83 MB', text: 'of memory for a station, with the full charging stack'},
  {value: '3', text: 'OCPP versions, side by side in one fleet'},
];

function Numbers(): ReactNode {
  return (
    <section className={styles.numbers} aria-label="In numbers">
      <dl>
        {NUMBERS.map(({value, text}) => (
          <div key={value}>
            <dt>{text}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
      <p>
        <Link to="/docs/measurements">How we measured</Link>
      </p>
    </section>
  );
}

function Why(): ReactNode {
  return (
    <Section
      kicker="Why"
      title="A script sends what its author expects. A charger does not."
      lede="Most simulators replay messages that somebody wrote. virtual-evse simulates the physical world instead, and lets the charger decide."
    >
      <div className={styles.columns}>
        <div className={styles.card}>
          <h3>A scripted simulator</h3>
          <p>
            It sends <code>StartTransaction</code>, because line 12 says so. After a lost
            connection it does what the author thought of. Your CSMS passes, and then fails
            with the first real station.
          </p>
        </div>
        <div className={styles.card}>
          <h3>virtual-evse</h3>
          <p>
            A car is plugged in and a driver shows a card. EVerest authorizes, starts the
            transaction, measures, queues what it cannot send, and tries again, as it does in
            a real charger.
          </p>
        </div>
      </div>
      <Architecture />
    </Section>
  );
}

function Fleet(): ReactNode {
  return (
    <Section
      alt
      kicker="Fleets"
      title="Up to 100 stations, on one screen"
      lede="Start a car park with one command. Read every message of every station, and step in by hand while it runs."
    >
      <div className={styles.columns}>
        <Screen
          name="station"
          title="One station, live"
          alt="The terminal interface. On the left twelve stations that charge. On the right the state of one station and its OCPP messages."
        />
        <Screen
          name="filter"
          title="All stations with OCPP 2.1, marked"
          alt="The terminal interface with the filter 2.1. Four stations remain, and all four are marked."
        />
      </div>
      <AnswersChart />
      <p>
        <Link to="/docs/guides/fleets">Run a fleet</Link>
        {' · '}
        <Link to="/docs/guides/terminal-interface">See the terminal interface</Link>
      </p>
    </Section>
  );
}

const PROFILES = [
  {number: 0, uses: 'No password and no TLS'},
  {number: 1, uses: 'A password'},
  {number: 2, uses: 'A password, over TLS'},
  {number: 3, uses: 'A client certificate, over TLS'},
];

const ENROL = `vevse fleet run --config fleet.yml \\
  --csms-root-ca ca.crt --enrol http://localhost:8100`;

const STATION_CA = `vevse ca create --organization evcore
vevse fleet run --config fleet.yml --csms-root-ca ca.crt \\
  --station-ca station-ca.crt --station-ca-key station-ca.key`;

function Security(): ReactNode {
  return (
    <Section
      kicker="Security"
      title="Passwords, TLS and client certificates"
      lede="The stations run with security profiles 0 to 3, in OCPP 1.6, 2.0.1 and 2.1. A whole fleet can get its client certificates with one command."
    >
      <div className={styles.table}>
        <table>
          <thead>
            <tr>
              <th scope="col">Security profile</th>
              <th scope="col">The station uses</th>
            </tr>
          </thead>
          <tbody>
            {PROFILES.map(({number, uses}) => (
              <tr key={number}>
                <td>{number}</td>
                <td>{uses}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className={styles.columns}>
        <div>
          <Terminal title="Your CSMS signs the certificates">{ENROL}</Terminal>
          <p className={styles.note}>
            Each station asks for its certificate over OCPP. Your CSMS signs it, and moves the
            station to profile 3. An Octane adapter registers the stations.
          </p>
        </div>
        <div>
          <Terminal title="Or a test CA of your own signs them">{STATION_CA}</Terminal>
          <p className={styles.note}>
            For a CSMS that does not sign certificates. It only has to trust the CA.
          </p>
        </div>
      </div>
      <p>
        <Link to="/docs/guides/connect-your-csms#security-profiles">Security profiles</Link>
      </p>
    </Section>
  );
}

const COMMANDS = `vevse fleet start --config examples/car-park.yml --output json
vevse fleet status --output json
vevse fleet do unplug --station cp002 --output json`;

const OUTPUT = `{"action":"fleet started","result":"ok"}
{"started":"2026-12-31T07:40:53Z","finished":false,"speed":10, …
{"action":"did unplug","result":"ok"}`;

const OPERATIONS = [
  {does: 'Start and stop one station', key: 's, d', command: 'vevse station start, stop'},
  {does: 'Start a fleet', key: 'n', command: 'vevse fleet start'},
  {does: 'Read the state, and the answers of your CSMS', key: '1, 2, 3', command: 'vevse fleet status'},
  {does: 'Read the OCPP messages of a station', key: '0', command: 'vevse messages'},
  {does: 'Pick what happens from a list', key: 'A', command: 'vevse run, with a script'},
  {does: 'Plug in, unplug', key: 'p, u', command: 'vevse fleet do plug-in, unplug'},
  {does: 'Show a card', key: 't', command: 'vevse fleet do token'},
  {does: 'Change the power, pause, resume', key: ':', command: 'vevse fleet do demand, pause, resume'},
  {does: 'Leak current to earth', key: 'f', command: 'vevse fleet do car-fault'},
  {does: 'Cut the network, bring it back', key: 'n, N', command: 'vevse fleet do network-down, network-up'},
  {does: 'Slow down or break the network', key: 'A', command: 'vevse network degrade'},
  {does: 'Press the emergency stop, jam the cable lock', key: 'A', command: 'vevse fault raise'},
  {does: 'Cut the power', key: 'r', command: 'vevse fleet do reboot'},
  {does: 'One action on many stations', key: 'space, a', command: 'vevse fleet do … --station, --all'},
  {does: 'Run a script on one station', key: 'R', command: 'vevse run'},
  {does: 'Read the charging session events', key: 'w', command: 'vevse events'},
  {does: 'Go faster or slower', key: '+, -', command: 'vevse fleet speed'},
  {does: 'Stop the fleet', key: 'S', command: 'vevse fleet stop'},
  {does: 'List the stations and cards for your CSMS', key: 'i', command: 'vevse fleet list'},
  {does: 'Read the load of the machine', key: 'm', command: 'vevse fleet machine'},
  {does: 'Make a test CA', key: 'C', command: 'vevse ca create'},
];

function Drive(): ReactNode {
  return (
    <Section
      alt
      kicker="TUI and CLI"
      title="On the screen for you. In commands for your software and your AI."
      lede="The TUI and the CLI have the same operations. Both drive the same server, so you can watch the screen while a script or an AI agent does the work."
    >
      <div className={styles.columns}>
        <div>
          <h3>The TUI, for people</h3>
          <Screen
            name="command"
            title="vevse tui"
            alt="The terminal interface with four marked stations. The line at the bottom has the action demand 10 1."
          />
          <p className={styles.note}>
            See the whole fleet, and press a key to step in.{' '}
            <Link to="/docs/guides/terminal-interface">The terminal interface</Link>
          </p>
        </div>
        <div>
          <h3>The CLI, for programs and AI agents</h3>
          <div className={styles.stack}>
            <Terminal title="Commands">{COMMANDS}</Terminal>
            <Terminal title="The output">{OUTPUT}</Terminal>
          </div>
          <p className={styles.note}>
            There is no MCP server, and you do not need one. An AI agent that can run shell
            commands can test your CSMS: each command has <code>--help</code>, JSON output and
            an exit code. <Link to="/docs/guides/ai-agents">Set up your AI agent</Link>
          </p>
        </div>
      </div>
      <div className={styles.table}>
        <table>
          <thead>
            <tr>
              <th scope="col">Operation</th>
              <th scope="col">Key in the TUI</th>
              <th scope="col">Command</th>
            </tr>
          </thead>
          <tbody>
            {OPERATIONS.map(({does, key, command}) => (
              <tr key={does}>
                <td>{does}</td>
                <td><kbd>{key}</kbd></td>
                <td><code>{command}</code></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p>
        For a station outside a fleet there are commands of its own, such as{' '}
        <code>vevse station start</code> and <code>vevse evse plug-in</code>.{' '}
        <Link to="/docs/reference/cli">All commands</Link>
      </p>
    </Section>
  );
}

const JOB = `charging:
  runs-on: ubuntu-latest
  container: ghcr.io/evcorehq/virtual-evse:${release}
  services:
    csms:
      image: ghcr.io/example/my-csms:latest
  steps:
    - uses: actions/checkout@v7
    - run: bash charging/session.sh
      env:
        CSMS_URL: ws://csms:9000/
        OCPP_VERSION: "2.0.1"`;

const CHECKS = `ok: vevse serve is up
ok: the CSMS answers BootNotification
ok: the CSMS accepts the station
ok: the CSMS answers the start of the transaction
ok: the CSMS answers the end of the transaction`;

function Ci(): ReactNode {
  return (
    <Section
      kicker="CI"
      title="A charging session on every pull request"
      lede="The job runs in the virtual-evse image, next to your CSMS. It takes less than a minute, and fails when the CSMS does not answer."
    >
      <div className={styles.columns}>
        <Terminal title=".github/workflows/charging.yml">{JOB}</Terminal>
        <div>
          <Terminal title="The output">{CHECKS}</Terminal>
          <p className={styles.note}>
            There is a job for GitLab CI too. <Link to="/docs/guides/ci">Set up CI</Link>
          </p>
        </div>
      </div>
    </Section>
  );
}

const IS = [
  'A station that behaves as a real one does, for any CSMS that speaks OCPP-J.',
  'A driver, a car, a cable and a network that you control.',
  'A test of TLS and client certificates, with every OCPP security profile.',
  'A load of up to 100 stations, each with a stack of its own.',
];

const IS_NOT = [
  'A check against the OCPP specification. Octane does that.',
  'A certification. Only the Open Charge Alliance certifies OCPP products.',
  'A simulator of DC charging or ISO 15118, for now.',
];

function IsAndIsNot(): ReactNode {
  return (
    <Section
      alt
      kicker="What to expect"
      title="What it is, and what it is not"
      lede={
        <>
          For the specification, message by message, use{' '}
          <Link to="https://evcorehq.github.io/octane/">Octane</Link>, by the same project.{' '}
          <Link to="/docs/virtual-evse-or-octane">Compare the two</Link>
        </>
      }
    >
      <div className={styles.columns}>
        <div>
          <h3>It is</h3>
          <ul>{IS.map((text) => <li key={text}>{text}</li>)}</ul>
        </div>
        <div>
          <h3>It is not</h3>
          <ul>{IS_NOT.map((text) => <li key={text}>{text}</li>)}</ul>
        </div>
      </div>
    </Section>
  );
}

const INSTALL = `go install github.com/evcorehq/virtual-evse/cmd/vevse@v${release}
git clone https://github.com/evcorehq/virtual-evse
cd virtual-evse
vevse serve --backend docker --data-dir "$HOME/vevse"`;

const CHARGE = `vevse station start --profile examples/station.json
vevse run examples/session.txt --station cp001 \\
  --id AABBCCDD --speed 10
vevse messages --station cp001`;

function Start(): ReactNode {
  return (
    <Section
      kicker="Start"
      title="Your first charge in a few minutes"
      lede="You need Docker, Go and the address of a CSMS. Your CSMS must know the station cp001 and the card AABBCCDD. Write its address in examples/station.json first."
    >
      <div className={styles.columns}>
        <Terminal title="1. Install, and start the server">{INSTALL}</Terminal>
        <Terminal title="2. In a second terminal, charge a car">{CHARGE}</Terminal>
      </div>
      <div className={styles.ctas}>
        <Link className={styles.primary} to="/docs/getting-started">
          Every step, with the output
        </Link>
      </div>
    </Section>
  );
}

export default function Home(): ReactNode {
  return (
    <Layout
      title="Virtual charging stations for testing a CSMS"
      description="Test your CSMS with the software of real charging stations: OCPP 1.6, 2.0.1 and 2.1, one station or a hundred, on your machine or in CI."
    >
      <main>
        <Hero />
        <Numbers />
        <Why />
        <Section
          alt
          kicker="Messages"
          title="Say what happens. Read what your CSMS gets."
          lede="Three recorded sessions of the same script, one for each OCPP version. Choose a step, and open a message."
        >
          <SessionExplorer />
        </Section>
        <Section
          kicker="Cars"
          title="No two cars charge alike"
          lede="Give a fleet several cars, each with its own power, pauses and habits. This is what four of them look like from the CSMS."
        >
          <CarsChart />
          <p>
            <Link to="/docs/guides/cars-and-events">Cars and random events</Link>
          </p>
        </Section>
        <Section
          alt
          kicker="By hand"
          title="Pick what happens to one charger. Watch your CSMS react."
          lede="A list has everything that can happen at a charger: start and stop a session, leave the cable in, jam its lock, show another card, press the emergency stop, crash, or make the network slow, silent or unstable. Press enter or click."
        >
          <Recording
            name="actions"
            title="vevse tui, then A"
            alt="The list of actions next to the OCPP messages of a station. A session starts, somebody presses the emergency stop and releases it, and then the cable stays locked after the stop."
            caption="A session with an emergency stop, and a cable that stays locked at the end. OCPP 2.0.1."
          />
          <p>
            <Link to="/docs/guides/terminal-interface#do-anything-to-one-charger-a">
              Do anything to one charger
            </Link>
          </p>
        </Section>
        <Section
          kicker="Faults"
          title="Pull the network cable. See what arrives later."
          lede="A real station goes on without its CSMS, and sends everything when the connection is back. Cut the network or the power, show a wrong card, or leak current to earth."
        >
          <Recording
            name="network-loss"
            title="The car leaves while the station is offline"
            alt="Two panes. A car charges at the station cp020. The network goes down, and the car leaves: no message appears. When the network is back, the station sends StopTransaction with the earlier time."
            caption="StopTransaction arrives after the network is back, with the time at which the car left."
          />
          <OfflineChart />
          <p>
            <Link to="/docs/guides/network-and-faults">Network loss and faults</Link>
          </p>
        </Section>
        <Fleet />
        <Security />
        <Drive />
        <Ci />
        <IsAndIsNot />
        <Start />
      </main>
    </Layout>
  );
}
