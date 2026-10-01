/**
 * Works out where a booking is in its life, using only what the booking data can prove.
 *
 * Today the backend only sends the start and end of a booking, so the phases are based on
 * time alone. When it also sends startNotifiedAt and endNotifiedAt, which it stores but does
 * not return, the finer phases below light up without further changes.
 */

export const BOOKING_PHASES = {
  SCHEDULED: 'scheduled',
  PREPARING: 'preparing',
  IN_PROGRESS: 'inProgress',
  READY: 'ready',
  FINISHED: 'finished',
  RELEASED: 'released'
};

export const BOOKING_GROUPS = {
  CURRENT: 'current',
  UPCOMING: 'upcoming',
  PAST: 'past'
};

const toTime = (value) => (value instanceof Date ? value.getTime() : new Date(value).getTime());

/**
 * Sorts a booking into now, upcoming or past.
 * @param {Object} booking - A booking with start and end
 * @param {Date} [now=new Date()] - The moment to compare against
 * @returns {string} One of BOOKING_GROUPS
 */
export const classifyBooking = (booking, now = new Date()) => {
  const currentTime = now.getTime();
  if (toTime(booking.start) > currentTime) return BOOKING_GROUPS.UPCOMING;
  if (toTime(booking.end) > currentTime) return BOOKING_GROUPS.CURRENT;
  return BOOKING_GROUPS.PAST;
};

/**
 * Works out the phase of a booking.
 * @param {Object} booking - A booking with start and end, and optionally startNotifiedAt and endNotifiedAt
 * @param {Date} [now=new Date()] - The moment to compare against
 * @returns {string} One of BOOKING_PHASES
 */
export const derivePhase = (booking, now = new Date()) => {
  const group = classifyBooking(booking, now);
  if (group === BOOKING_GROUPS.UPCOMING) {
    return booking.startNotifiedAt ? BOOKING_PHASES.PREPARING : BOOKING_PHASES.SCHEDULED;
  }
  if (group === BOOKING_GROUPS.CURRENT) {
    return booking.startNotifiedAt ? BOOKING_PHASES.READY : BOOKING_PHASES.IN_PROGRESS;
  }
  return booking.endNotifiedAt ? BOOKING_PHASES.RELEASED : BOOKING_PHASES.FINISHED;
};

/**
 * Works out how much of a booking's slot has already passed.
 * @param {Object} booking - A booking with start and end
 * @param {Date} [now=new Date()] - The moment to compare against
 * @returns {number} Percentage from 0 to 100
 */
export const computeElapsedPercent = (booking, now = new Date()) => {
  const start = toTime(booking.start);
  const end = toTime(booking.end);
  if (end <= start) return 100;
  const percent = ((now.getTime() - start) / (end - start)) * 100;
  return Math.min(100, Math.max(0, percent));
};
