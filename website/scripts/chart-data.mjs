// SPDX-License-Identifier: MIT

// Turns the message logs of docs/recordings/record-data.sh into the data of the
// charts: node scripts/chart-data.mjs DIR. It writes data/cars.json,
// data/sessions.json and data/car-park.json. Nothing is made up: each point is a meter value that a
// station sent, and each message is one that went over the wire.

import {readFileSync, writeFileSync} from 'node:fs';
import {dirname, join} from 'node:path';
import {fileURLToPath} from 'node:url';

const [dir] = process.argv.slice(2);
if (!dir) {
  throw new Error('usage: node scripts/chart-data.mjs DIR');
}
const data = join(dirname(dirname(fileURLToPath(import.meta.url))), 'data');

const lines = (file) => readFileSync(join(dir, file), 'utf8').split('\n').filter(Boolean);

/** The messages of a station. An answer gets the action of its request. */
function messages(station) {
  const actions = new Map();
  return lines(`${station}.messages`).map((line) => {
    const [, time, arrow, json] = /^(\S+) ([<>]) (.*)$/.exec(line);
    const [kind, id, ...rest] = JSON.parse(json);
    if (kind === 2) {
      actions.set(id, rest[0]);
    }
    return {
      at: Date.parse(time),
      sent: arrow === '>',
      request: kind === 2,
      action: actions.get(id),
      payload: rest.at(-1),
    };
  });
}

const eventTimes = (station) =>
  lines(`${station}.events`).map((line) => {
    const [time, , , name] = line.split(' ');
    return {at: Date.parse(time), name};
  });

/** The energy register in Wh, from the whole-station value of a sample. */
function energy({sampledValue}) {
  const total = sampledValue.find(
    ({measurand, phase}) => measurand === 'Energy.Active.Import.Register' && !phase,
  );
  return total && Number(total.value);
}

function car(name) {
  const plugged = eventTimes(name).find((event) => event.name === 'SessionStarted').at;
  const sent = messages(name);
  const seconds = (at) => Math.round((at - plugged) / 1000);
  const points = sent
    .filter(({action, request}) => request && action === 'MeterValues')
    .flatMap(({at, payload}) =>
      payload.meterValue
        .map((value) => ({
          measured: seconds(Date.parse(value.timestamp)),
          sent: seconds(at),
          wh: energy(value),
        }))
        .filter(({wh}) => wh !== undefined),
    );
  const stop = sent.find(({action, request}) => request && action === 'StopTransaction');
  return {
    name,
    points,
    stop: {
      measured: seconds(Date.parse(stop.payload.timestamp)),
      sent: seconds(stop.at),
      wh: stop.payload.meterStop,
    },
  };
}

// What the driver does, and the first session event that follows from it.
const STEPS = [
  ['boot', undefined],
  ['plug-in', 'SessionStarted'],
  ['token', 'Authorized'],
  ['wait', 'ChargingStarted'],
  ['unplug', 'StoppingCharging'],
];

function session(version) {
  const station = `session-${version.replaceAll('.', '')}`;
  const all = messages(station);
  const events = eventTimes(station);
  const starts = STEPS.map(([, event]) => events.find(({name}) => name === event)?.at ?? 0);
  // The card is read before the CSMS accepts it, so this step starts with the
  // Authorize request.
  starts[2] = all.find(({action}) => action === 'Authorize').at;
  // The status Charging goes out with the event, or a few milliseconds before.
  starts[3] -= 100;
  return {
    version,
    steps: STEPS.map(([name], index) => ({
      name,
      messages: all
        .filter(({at}) => at >= starts[index] && at < (starts[index + 1] ?? Infinity))
        .map(({at, sent, action, request, payload}) => ({
          ms: at - all[0].at,
          sent,
          action,
          request,
          payload,
        })),
    })),
  };
}

/** The answers of the CSMS, from the summary of `vevse fleet stop`. */
function carPark() {
  const summary = lines('car-park.txt');
  const [, completed, failed, ended] = summary
    .map((line) =>
      /^sessions: (\d+) completed, (\d+) failed, (\d+) ended/.exec(line))
    .find(Boolean)
    .map(Number);
  const start = summary.findIndex((line) => line.startsWith('ANSWERS OF THE CSMS'));
  const answers = summary.slice(start + 1).map((line) => {
    const [request, version, count, refused, average, longest] = line.split(/\s+/);
    const ms = (text) => {
      const [, value] = /^(\d+)ms$/.exec(text) ?? [];
      if (!value) {
        throw new Error(`not a time in milliseconds: ${text}`);
      }
      return Number(value);
    };
    return {
      request,
      version,
      count: Number(count),
      refused: Number(refused),
      average: ms(average),
      longest: ms(longest),
    };
  });
  return {completed, failed, ended, answers};
}

const write = (name, value) =>
  writeFileSync(join(data, name), `${JSON.stringify(value, null, 1)}\n`);

write('cars.json', ['commuter', 'fast-stop', 'plug-in-hybrid', 'bad-signal'].map(car));
write('sessions.json', ['1.6', '2.0.1', '2.1'].map(session));
write('car-park.json', carPark());
