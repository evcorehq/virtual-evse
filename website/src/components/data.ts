// SPDX-License-Identifier: MIT

import carParkData from '@site/data/car-park.json';
import carsData from '@site/data/cars.json';
import sessionsData from '@site/data/sessions.json';
import repository from '@site/src/data/repository.json';

export const REPO = 'https://github.com/evcorehq/virtual-evse';

/** The newest release, such as 0.4.0. */
export const release: string = repository.release;

export type ExampleFile = keyof typeof repository.examples;
export const examples: Record<ExampleFile, string> = repository.examples;

export interface MeterPoint {
  /** When the station measured, in seconds since the car was plugged in. */
  measured: number;
  /** When the message left the station, on the same clock. */
  sent: number;
  /** The energy of the charge so far. */
  wh: number;
}

export interface Car {
  name: string;
  points: MeterPoint[];
  stop: MeterPoint;
}

export const cars: Car[] = carsData;

export interface Message {
  ms: number;
  sent: boolean;
  action: string;
  request: boolean;
  payload: unknown;
}

export interface Session {
  version: string;
  steps: {name: string; messages: Message[]}[];
}

export const sessions: Session[] = sessionsData;

export interface Answer {
  request: string;
  version: string;
  count: number;
  refused: number;
  average: number;
  longest: number;
}

export const carPark: {
  completed: number;
  failed: number;
  ended: number;
  answers: Answer[];
} = carParkData;
