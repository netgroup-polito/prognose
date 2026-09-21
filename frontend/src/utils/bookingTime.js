/**
 * Human-readable descriptions of booking times.
 */
import moment from 'moment';
import { TIMELINE_SPAN_MONTH } from '../components/Booking/Timeline/timelineLayout';

const MILLISECONDS_PER_MINUTE = 60 * 1000;
const MINUTES_PER_HOUR = 60;
const MINUTES_PER_DAY = 24 * MINUTES_PER_HOUR;

/**
 * Describes a length of time in whole days, hours and minutes, keeping the two largest parts.
 * @param {number} milliseconds - The length of time
 * @param {Function} t - The translation function
 * @returns {string} For example "1 day 6 hours" or "25 minutes"
 */
export const describeDuration = (milliseconds, t) => {
  const totalMinutes = Math.max(1, Math.round(Math.abs(milliseconds) / MILLISECONDS_PER_MINUTE));
  const days = Math.floor(totalMinutes / MINUTES_PER_DAY);
  const hours = Math.floor((totalMinutes % MINUTES_PER_DAY) / MINUTES_PER_HOUR);
  const minutes = totalMinutes % MINUTES_PER_HOUR;

  const parts = [
    days > 0 ? t('bookingTime.days', { count: days }) : null,
    hours > 0 ? t('bookingTime.hours', { count: hours }) : null,
    days === 0 && minutes > 0 ? t('bookingTime.minutes', { count: minutes }) : null
  ].filter(Boolean);

  return parts.slice(0, 2).join(' ');
};

/**
 * Describes the span of a booking, showing the date once when it starts and ends on the same day.
 * @param {Date} start - When the booking starts
 * @param {Date} end - When the booking ends
 * @returns {string} For example "Tue 8 Sep, 09:00–17:00" or "Tue 8 Sep 09:00 – Thu 10 Sep 18:00"
 */
export const formatBookingRange = (start, end) => {
  const startMoment = moment(start);
  const endMoment = moment(end);
  const showYear = !startMoment.isSame(moment(), 'year') || !endMoment.isSame(startMoment, 'year');
  const dayFormat = showYear ? 'ddd D MMM YYYY' : 'ddd D MMM';

  if (startMoment.isSame(endMoment, 'day')) {
    return `${startMoment.format(dayFormat)}, ${startMoment.format('HH:mm')}–${endMoment.format('HH:mm')}`;
  }
  return `${startMoment.format(`${dayFormat} HH:mm`)} – ${endMoment.format(`${dayFormat} HH:mm`)}`;
};

/**
 * Reads a time of day typed by a person, accepting forms such as "9", "930", "9:30" or "09.30".
 * @param {string} text - What was typed
 * @returns {{hours: number, minutes: number}|null} The time, or null when it cannot be read
 */
export const parseTimeOfDay = (text) => {
  const normalised = (text || '').trim().replace(/[.,h]/gi, ':');
  const match = normalised.match(/^(\d{1,2})(?::?(\d{2}))?$/);
  if (!match) return null;
  const hours = Number(match[1]);
  const minutes = match[2] ? Number(match[2]) : 0;
  if (hours > 23 || minutes > 59) return null;
  return { hours, minutes };
};

/**
 * Names the period a timeline shows, the way calendar apps title their current view.
 * The year is added only when the period is not in the current year.
 * @param {Object} timelineWindow - A window from createTimelineWindow, whose end is exclusive
 * @returns {string} For example "15 September", "14–20 September", "28 September – 4 October" or "September"
 */
export const formatTimelineWindowLabel = (timelineWindow) => {
  const firstDay = moment(timelineWindow.start);
  const lastDay = moment(timelineWindow.end).subtract(1, 'millisecond');
  const yearSuffix = (day) => (day.isSame(moment(), 'year') ? '' : ` ${day.format('YYYY')}`);

  if (timelineWindow.span === TIMELINE_SPAN_MONTH) {
    return `${firstDay.format('MMMM')}${yearSuffix(firstDay)}`;
  }
  if (firstDay.isSame(lastDay, 'day')) {
    return `${firstDay.format('D MMMM')}${yearSuffix(firstDay)}`;
  }
  if (firstDay.isSame(lastDay, 'month')) {
    return `${firstDay.format('D')}–${lastDay.format('D MMMM')}${yearSuffix(lastDay)}`;
  }
  if (firstDay.isSame(lastDay, 'year')) {
    return `${firstDay.format('D MMMM')} – ${lastDay.format('D MMMM')}${yearSuffix(lastDay)}`;
  }
  return `${firstDay.format('D MMMM YYYY')} – ${lastDay.format('D MMMM YYYY')}`;
};
