// SPDX-License-Identifier: MIT

import {
  useEffect,
  useRef,
  useState,
  type PointerEvent,
  type ReactNode,
  type RefObject,
} from 'react';
import styles from './Charts.module.css';
import {carPark, cars, type Car, type MeterPoint} from './data';

const COLORS = ['var(--chart-1)', 'var(--chart-2)', 'var(--chart-3)'];

/** The width of an element, so that the text of a chart keeps its size. */
function useWidth(): [RefObject<HTMLDivElement | null>, number] {
  const ref = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(640);
  useEffect(() => {
    const observer = new ResizeObserver(([entry]) => setWidth(entry.contentRect.width));
    if (ref.current) {
      observer.observe(ref.current);
    }
    return () => observer.disconnect();
  }, []);
  return [ref, width];
}

function Chart({title, subtitle, columns, rows, children}: {
  title: string;
  subtitle: ReactNode;
  columns: string[];
  rows: (string | number)[][];
  children: ReactNode;
}): ReactNode {
  return (
    <figure className={styles.chart}>
      <figcaption>
        <p className={styles.title}>{title}</p>
        <p className={styles.subtitle}>{subtitle}</p>
      </figcaption>
      {children}
      <details className={styles.data}>
        <summary>The numbers as a table</summary>
        <div>
          <table>
            <thead>
              <tr>
                {columns.map((column) => (
                  <th key={column}>{column}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => (
                <tr key={row.join()}>
                  {row.map((cell, index) => (
                    <td key={columns[index]}>{cell}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </details>
    </figure>
  );
}

const clock = (seconds: number) =>
  `${Math.floor(seconds / 60)}:${String(Math.round(seconds % 60)).padStart(2, '0')}`;

interface Point {
  x: number;
  y: number;
}

/** A plot over time, with a crosshair that finds the nearest point. */
function TimePlot({points, xMax, yMax, yTicks, unit, height, label, tooltip, children}: {
  points: Point[];
  xMax: number;
  yMax: number;
  yTicks: number[];
  unit: string;
  height: number;
  label: string;
  tooltip: (index: number) => ReactNode;
  children: (x: (value: number) => number, y: (value: number) => number) => ReactNode;
}): ReactNode {
  const [ref, width] = useWidth();
  const [hover, setHover] = useState<number>();
  const left = 34;
  const bottom = 22;
  const top = 18;
  const x = (value: number) => left + (value / xMax) * (width - left - 8);
  const y = (value: number) => top + (1 - value / yMax) * (height - top - bottom);
  const minutes = Math.floor(xMax / 60);
  const every = minutes > 10 && width < 420 ? 4 : 2;

  const move = (event: PointerEvent<SVGSVGElement>) => {
    const at = event.clientX - event.currentTarget.getBoundingClientRect().left;
    let nearest = 0;
    points.forEach((point, index) => {
      if (Math.abs(x(point.x) - at) < Math.abs(x(points[nearest].x) - at)) {
        nearest = index;
      }
    });
    setHover(nearest);
  };
  const chosen = hover === undefined ? undefined : points[hover];

  return (
    <div className={styles.plot} ref={ref}>
      <svg
        height={height}
        role="img"
        aria-label={label}
        onPointerMove={move}
        onPointerDown={move}
        onPointerLeave={() => setHover(undefined)}
      >
        {yTicks.map((tick) => (
          <g key={tick}>
            <line className={styles.grid} x1={left} x2={width - 8} y1={y(tick)} y2={y(tick)} />
            <text x={left - 6} y={y(tick) + 4} textAnchor="end">
              {tick}
            </text>
          </g>
        ))}
        <text x={left - 6} y={10} textAnchor="end">
          {unit}
        </text>
        {Array.from({length: Math.floor(minutes / every) + 1}, (_, index) => index * every).map(
          (minute) => (
            <text key={minute} x={x(minute * 60)} y={height - 5} textAnchor="middle">
              {minute === 0 ? '0' : `${minute} min`}
            </text>
          ),
        )}
        {children(x, y)}
        {chosen && (
          <g>
            <line
              className={styles.crosshair}
              x1={x(chosen.x)}
              x2={x(chosen.x)}
              y1={top}
              y2={height - bottom}
            />
            <circle
              cx={x(chosen.x)}
              cy={y(chosen.y)}
              r={5}
              fill={COLORS[0]}
              stroke="var(--chart-surface)"
              strokeWidth={2}
            />
          </g>
        )}
      </svg>
      {chosen && hover !== undefined && (
        <div
          className={styles.tooltip}
          style={
            x(chosen.x) > width / 2
              ? {right: width - x(chosen.x) + 10}
              : {left: x(chosen.x) + 10}
          }
        >
          {tooltip(hover)}
        </div>
      )}
    </div>
  );
}

const CARS: Record<string, {title: string; text: string}> = {
  commuter: {
    title: 'commuter',
    text: 'Three phases at 16 A, then less, then full.',
  },
  'fast-stop': {
    title: 'fast-stop',
    text: 'Three phases at 32 A, after a wrong card.',
  },
  'plug-in-hybrid': {
    title: 'plug-in-hybrid',
    text: 'One phase, a pause, then a second charge.',
  },
  'bad-signal': {
    title: 'bad-signal',
    text: 'The network breaks twice. The charge goes on.',
  },
};

const WINDOW = 30;

/** The average power of the last 30 seconds, from the energy register. */
function powerOf({points}: Car): Point[] {
  return points.flatMap((point) => {
    const before = points.filter(({measured}) => measured <= point.measured - WINDOW).at(-1);
    if (!before) {
      return [];
    }
    const seconds = point.measured - before.measured;
    return [{x: point.measured, y: ((point.wh - before.wh) * 3.6) / seconds}];
  });
}

const path = (points: Point[], x: (value: number) => number, y: (value: number) => number) =>
  points.map((point, index) => `${index ? 'L' : 'M'}${x(point.x)},${y(point.y)}`).join('');

export function CarsChart(): ReactNode {
  const all = cars.map((car) => ({car, points: powerOf(car)}));
  return (
    <Chart
      title="Four cars, as the CSMS sees them"
      subtitle={
        <>
          Power in kW since the car was plugged in: the average of 30 seconds, from the energy
          values that the stations sent every 10 seconds. One recorded charge of each car in{' '}
          <code>rig/cars.yml</code>, at normal speed.
        </>
      }
      columns={['Car', 'Time', 'Power (kW)']}
      rows={all.flatMap(({car, points}) =>
        points.map(({x, y}) => [car.name, clock(x), y.toFixed(1)]),
      )}
    >
      <div className={styles.multiples}>
        {all.map(({car, points}) => (
          <div key={car.name}>
            <h4>{CARS[car.name].title}</h4>
            <p>{CARS[car.name].text}</p>
            <TimePlot
              points={points}
              xMax={900}
              yMax={24}
              yTicks={[0, 8, 16, 24]}
              unit="kW"
              height={170}
              label={`Power of the car ${car.name} over time. ${CARS[car.name].text}`}
              tooltip={(index) => (
                <>
                  <strong>{points[index].y.toFixed(1)} kW</strong>
                  <br />
                  {clock(points[index].x)} after plug-in
                </>
              )}
            >
              {(x, y) => (
                <>
                  <path
                    d={`${path(points, x, y)}L${x(points[points.length - 1].x)},${y(0)}L${x(points[0].x)},${y(0)}Z`}
                    fill={COLORS[0]}
                    opacity={0.1}
                  />
                  <path
                    d={path(points, x, y)}
                    fill="none"
                    stroke={COLORS[0]}
                    strokeWidth={2}
                    strokeLinejoin="round"
                    strokeLinecap="round"
                  />
                </>
              )}
            </TimePlot>
          </div>
        ))}
      </div>
    </Chart>
  );
}

const delayOf = ({measured, sent}: MeterPoint) => Math.max(0, sent - measured);

export function OfflineChart(): ReactNode {
  const car = cars.find(({name}) => name === 'bad-signal');
  if (!car) {
    throw new Error('data/cars.json has no car bad-signal');
  }
  const readings = [...car.points, car.stop];
  const points = readings.map((reading) => ({x: reading.measured, y: delayOf(reading)}));
  const kept = points.filter(({y}) => y > 5).length;
  return (
    <Chart
      title={`${kept} readings waited in the station, and none was lost`}
      subtitle="Each dot is a meter value, or the end of the transaction (the last dot). Its height is the time that the station kept it before it could send it. The network was down during the two slopes."
      columns={['Measured', 'Sent', 'Kept (s)', 'Energy (Wh)']}
      rows={readings.map((reading) => [
        clock(reading.measured),
        clock(reading.sent),
        delayOf(reading),
        reading.wh,
      ])}
    >
      <TimePlot
        points={points}
        xMax={900}
        yMax={300}
        yTicks={[0, 100, 200, 300]}
        unit="s"
        height={260}
        label="How long the station kept each meter value. Close to zero while the network is up, and up to the length of the outage while it is down."
        tooltip={(index) => (
          <>
            <strong>{points[index].y} s in the station</strong>
            <br />
            measured at {clock(points[index].x)}, {readings[index].wh} Wh
          </>
        )}
      >
        {(x, y) =>
          points.map((point) => (
            <circle
              key={point.x}
              cx={x(point.x)}
              cy={y(point.y)}
              r={4}
              fill={COLORS[0]}
              stroke="var(--chart-surface)"
              strokeWidth={1}
            />
          ))
        }
      </TimePlot>
    </Chart>
  );
}

const VERSIONS = ['1.6', '2.0.1', '2.1'];

/** The height of a request name and of a bar, in pixels. */
const NAME = 32;
const BAR = 16;

export function AnswersChart(): ReactNode {
  const [ref, width] = useWidth();
  const requests = Array.from(new Set(carPark.answers.map(({request}) => request))).sort();
  // Each request has a line for its name, and a bar for each version.
  const groups = requests.map((request) => ({
    request,
    answers: carPark.answers.filter((answer) => answer.request === request),
  }));
  const heightOf = (count: number, bars: number) => count * NAME + bars * BAR;
  const topOf = (group: number) =>
    heightOf(group, groups.slice(0, group).flatMap(({answers}) => answers).length);
  const max = Math.max(...carPark.answers.map(({average}) => average));
  const left = 48;
  const scale = (ms: number) => (ms / max) * (width - left - 60);
  return (
    <Chart
      title="How fast the CSMS answered"
      subtitle="The average time in milliseconds, as the stations saw it. From the run of examples/car-park.yml against the evcore engine, with the stations and the CSMS on one machine with 4 CPUs."
      columns={['Request', 'OCPP', 'Count', 'Refused', 'Average (ms)', 'Longest (ms)']}
      rows={carPark.answers.map((answer) => [
        answer.request,
        answer.version,
        answer.count,
        answer.refused,
        answer.average,
        answer.longest,
      ])}
    >
      <ul className={styles.legend}>
        {VERSIONS.map((version, index) => (
          <li key={version}>
            <span className={styles.swatch} style={{background: COLORS[index]}} />
            OCPP {version}
          </li>
        ))}
      </ul>
      <div className={styles.plot} ref={ref}>
        <svg
          height={heightOf(requests.length, carPark.answers.length)}
          role="img"
          aria-label="The average answer time of each request. The table below has the numbers."
        >
          {groups.map(({request, answers}, group) => (
            <g key={request}>
              <text className={styles.strong} x={0} y={topOf(group) + NAME - 8}>
                {request}
              </text>
              {answers.map((answer, index) => {
                const top = topOf(group) + NAME + index * BAR;
                const end = left + scale(answer.average);
                return (
                  <g key={answer.version}>
                    <title>
                      {`${request}, OCPP ${answer.version}: ${answer.count} requests, ${answer.average} ms on average, ${answer.longest} ms at most`}
                    </title>
                    <rect x={0} y={top} width={width} height={BAR} fill="transparent" />
                    <text x={left - 8} y={top + 11} textAnchor="end">
                      {answer.version}
                    </text>
                    <path
                      d={`M${left},${top + 1}H${end - 4}a4,4 0 0 1 4,4v5a4,4 0 0 1 -4,4H${left}Z`}
                      fill={COLORS[VERSIONS.indexOf(answer.version)]}
                    />
                    <text x={end + 6} y={top + 11}>
                      {`${answer.average} ms`}
                    </text>
                  </g>
                );
              })}
            </g>
          ))}
        </svg>
      </div>
    </Chart>
  );
}

/** From docs/load-run.md, the fleets of 100 stations on 2026-12-29. */
const LOAD = [
  {version: '1.6', memory: 81},
  {version: '2.0.1', memory: 83},
  {version: '2.1', memory: 83},
];
const LIMITS = [
  {stations: 10}, {stations: 25}, {stations: 50}, {stations: 75}, {stations: 100},
].map(({stations}) => ({stations, gb: (stations * 0.1).toFixed(1), cpus: stations / 20}));

export function MemoryChart(): ReactNode {
  const [ref, width] = useWidth();
  const scale = (mb: number) => (mb / 100) * (width - 48 - 60);
  return (
    <Chart
      title="Memory of one station"
      subtitle="The container with the full EVerest stack, in MB, in fleets of 100 stations. The three versions need almost the same."
      columns={['OCPP', 'Memory (MB)']}
      rows={LOAD.map(({version, memory}) => [version, memory])}
    >
      <div className={styles.plot} ref={ref}>
        <svg height={90} role="img" aria-label="A station needs 81 MB with OCPP 1.6, and 83 MB with 2.0.1 and 2.1.">
          {LOAD.map(({version, memory}, index) => (
            <g key={version}>
              <title>{`OCPP ${version}: ${memory} MB`}</title>
              <text x={40} y={index * 30 + 19} textAnchor="end">
                {version}
              </text>
              <path
                d={`M48,${index * 30 + 5}h${scale(memory) - 4}a4,4 0 0 1 4,4v12a4,4 0 0 1 -4,4h-${scale(memory) - 4}Z`}
                fill={COLORS[index]}
              />
              <text className={styles.strong} x={56 + scale(memory)} y={index * 30 + 19}>
                {memory} MB
              </text>
            </g>
          ))}
        </svg>
      </div>
    </Chart>
  );
}

/** What a machine must have free, by the rule of ADR 0016. */
export function MachineTable(): ReactNode {
  return (
    <table>
      <thead>
        <tr>
          <th>Stations</th>
          <th>Free memory for them</th>
          <th>Idle CPUs</th>
        </tr>
      </thead>
      <tbody>
        {LIMITS.map(({stations, gb, cpus}) => (
          <tr key={stations}>
            <td>{stations}</td>
            <td>{gb} GB</td>
            <td>{cpus}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
