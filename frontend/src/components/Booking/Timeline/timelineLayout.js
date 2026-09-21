/**
 * Layout maths for the resource timeline.
 *
 * Everything here is pure and free of React and of the DOM, so it can be tested
 * on its own. Positions are percentages of the visible window rather than pixels,
 * so the same numbers stay correct whether the time field is stretched across a
 * wide monitor or scrolled inside a narrow one.
 */
import moment from 'moment';
import { findLinkedResourceIds } from '../../../utils/resourceRelations';
import { timePeriodsOverlap } from '../../../utils/dateUtils';

export const TIMELINE_SPAN_DAY = 'day';
export const TIMELINE_SPAN_WEEK = 'week';
export const TIMELINE_SPAN_MONTH = 'month';

// Every fixed size here is a multiple of four so that it lands on a whole device
// pixel at the common display scalings (1x, 1.25x, 1.5x, 2x). Off-grid rows make
// Chrome resample the sticky rail and its text turns soft.
export const RAIL_WIDTH_IN_PIXELS = 216;
export const NARROW_RAIL_WIDTH_IN_PIXELS = 136;
export const LANE_HEIGHT_IN_PIXELS = 40;
export const SCALE_HEIGHT_IN_PIXELS = 56;
export const GROUP_HEADER_HEIGHT_IN_PIXELS = 44;
export const MAXIMUM_ROWS_PER_LANE = 2;

const MINIMUM_COLUMN_WIDTH_IN_PIXELS = {
  [TIMELINE_SPAN_DAY]: 40,
  [TIMELINE_SPAN_WEEK]: 128,
  [TIMELINE_SPAN_MONTH]: 36
};

const SNAP_MINUTES_BY_SPAN = {
  [TIMELINE_SPAN_DAY]: 15,
  [TIMELINE_SPAN_WEEK]: 60,
  [TIMELINE_SPAN_MONTH]: 60
};

const DEFAULT_BOOKING_LENGTH_IN_MINUTES = 60;
const DEFAULT_START_HOUR_FOR_DAY_SIZED_COLUMNS = 9;
const WORKING_DAY_FIRST_HOUR = 8;
const WORKING_DAY_LAST_HOUR = 20;

const toMilliseconds = (value) =>
  value instanceof Date ? value.getTime() : new Date(value).getTime();

const roundPercent = (value) => Math.round(value * 10000) / 10000;

const clampPercent = (value) => Math.min(100, Math.max(0, value));

// Numeric collation so that Hu1/0/2 sorts before Hu1/0/10 rather than after it.
const compareByName = (first, second) =>
  (first.name || '').localeCompare(second.name || '', undefined, {
    sensitivity: 'base',
    numeric: true
  });

/**
 * Builds the half-open time window the timeline renders.
 * The end is exclusive, so a booking finishing exactly at midnight sits flush
 * against the right edge instead of spilling past it.
 * @param {string} span - One of 'day', 'week' or 'month'
 * @param {Date} referenceDate - The date the window covers
 * @returns {{span: string, start: Date, end: Date}} The window
 */
export const createTimelineWindow = (span, referenceDate) => {
  if (span === TIMELINE_SPAN_DAY) {
    const start = moment(referenceDate).startOf('day');
    return { span, start: start.toDate(), end: start.clone().add(1, 'day').toDate() };
  }
  if (span === TIMELINE_SPAN_MONTH) {
    const start = moment(referenceDate).startOf('month');
    return { span, start: start.toDate(), end: start.clone().add(1, 'month').toDate() };
  }
  const start = moment(referenceDate).startOf('isoWeek');
  return {
    span: TIMELINE_SPAN_WEEK,
    start: start.toDate(),
    end: start.clone().add(1, 'week').toDate()
  };
};

/**
 * Converts an instant into its horizontal position within a window.
 * @param {Object} timelineWindow - A window from createTimelineWindow
 * @param {Date|number|string} instant - The instant to place
 * @returns {number} Position as a percentage of the window width, clamped to 0..100
 */
export const computeInstantPercent = (timelineWindow, instant) => {
  const windowStart = timelineWindow.start.getTime();
  const windowLength = timelineWindow.end.getTime() - windowStart;
  if (windowLength <= 0) return 0;
  return clampPercent(((toMilliseconds(instant) - windowStart) / windowLength) * 100);
};

/**
 * Converts a horizontal position within a window back into an instant.
 * @param {Object} timelineWindow - A window from createTimelineWindow
 * @param {number} percent - Position as a percentage of the window width
 * @returns {Date} The instant at that position
 */
export const computeInstantForPercent = (timelineWindow, percent) => {
  const windowStart = timelineWindow.start.getTime();
  const windowLength = timelineWindow.end.getTime() - windowStart;
  return new Date(windowStart + (windowLength * clampPercent(percent)) / 100);
};

/**
 * Places a booking inside a window, clipping it to the visible edges.
 * A booking reaching past an edge is marked rather than quietly trimmed, so it
 * reads as continuing beyond the window instead of ending there.
 * @param {Object} booking - A booking carrying start and end
 * @param {Object} timelineWindow - A window from createTimelineWindow
 * @returns {Object|null} The positioned block, or null when it misses the window
 */
export const positionBookingInWindow = (booking, timelineWindow) => {
  if (!booking || !booking.start || !booking.end) return null;

  const windowStart = timelineWindow.start.getTime();
  const windowEnd = timelineWindow.end.getTime();
  const bookingStart = toMilliseconds(booking.start);
  const declaredEnd = toMilliseconds(booking.end);
  const bookingEnd = declaredEnd > bookingStart ? declaredEnd : bookingStart + 1;

  if (!timePeriodsOverlap(bookingStart, bookingEnd, windowStart, windowEnd)) return null;

  const visibleStart = Math.max(bookingStart, windowStart);
  const visibleEnd = Math.min(bookingEnd, windowEnd);
  const startPercent = computeInstantPercent(timelineWindow, visibleStart);
  const endPercent = computeInstantPercent(timelineWindow, visibleEnd);

  return {
    bookingId: booking.id,
    booking,
    startPercent: roundPercent(startPercent),
    widthPercent: roundPercent(Math.max(endPercent - startPercent, 0)),
    visibleStart: new Date(visibleStart),
    visibleEnd: new Date(visibleEnd),
    continuesBefore: bookingStart < windowStart,
    continuesAfter: bookingEnd > windowEnd,
    rowIndex: 0,
    overlapsAnother: false
  };
};

/**
 * Builds the ordered columns that make up the timeline scale.
 * Columns are produced by stepping through time rather than by dividing the
 * window evenly, so a 23 or 25 hour daylight saving day still lines up exactly.
 * @param {Object} timelineWindow - A window from createTimelineWindow
 * @returns {Array<Object>} Columns carrying percentage geometry and labels
 */
export const buildTimeColumns = (timelineWindow) => {
  const unit = timelineWindow.span === TIMELINE_SPAN_DAY ? 'hour' : 'day';
  const windowEnd = moment(timelineWindow.end);
  const today = moment().startOf('day');
  const columns = [];
  let cursor = moment(timelineWindow.start);

  while (cursor.isBefore(windowEnd)) {
    const next = moment.min(cursor.clone().add(1, unit), windowEnd);
    const isHourColumn = unit === 'hour';
    columns.push({
      key: cursor.toISOString(),
      start: cursor.toDate(),
      startPercent: roundPercent(computeInstantPercent(timelineWindow, cursor.valueOf())),
      widthPercent: roundPercent(
        computeInstantPercent(timelineWindow, next.valueOf()) -
          computeInstantPercent(timelineWindow, cursor.valueOf())
      ),
      primaryLabel: isHourColumn ? cursor.format('HH') : cursor.format('D'),
      secondaryLabel: isHourColumn ? null : cursor.format('ddd'),
      isMajor: isHourColumn ? cursor.hour() % 6 === 0 : cursor.isoWeekday() === 1,
      isOutsideWorkingHours: isHourColumn
        ? cursor.hour() < WORKING_DAY_FIRST_HOUR || cursor.hour() >= WORKING_DAY_LAST_HOUR
        : cursor.isoWeekday() > 5,
      isToday: cursor.clone().startOf('day').isSame(today)
    });
    cursor = next;
  }

  return columns;
};

/**
 * Computes the narrowest the scrollable time field may be for a window.
 * @param {Object} timelineWindow - A window from createTimelineWindow
 * @param {number} columnCount - How many columns the scale holds
 * @returns {number} Minimum track width in pixels
 */
export const computeTrackMinimumWidth = (timelineWindow, columnCount) =>
  columnCount *
  (MINIMUM_COLUMN_WIDTH_IN_PIXELS[timelineWindow.span] ||
    MINIMUM_COLUMN_WIDTH_IN_PIXELS[TIMELINE_SPAN_WEEK]);

/**
 * Packs the blocks of one lane into rows and flags genuine overlaps.
 * Bookings that merely sit back to back share a row, so a second row appears
 * only when two bookings really do overlap in time.
 * @param {Array<Object>} blocks - Blocks from positionBookingInWindow
 * @returns {{blocks: Array<Object>, rowCount: number, hasOverlap: boolean}} The packed lane
 */
export const assignBlockRows = (blocks) => {
  const ordered = [...blocks].sort(
    (first, second) =>
      first.visibleStart - second.visibleStart || first.visibleEnd - second.visibleEnd
  );
  const rowEndTimes = [];

  const packed = ordered.map((block) => {
    const startTime = block.visibleStart.getTime();
    let rowIndex = rowEndTimes.findIndex((endTime) => endTime <= startTime);
    if (rowIndex === -1) {
      rowEndTimes.push(block.visibleEnd.getTime());
      rowIndex = rowEndTimes.length - 1;
    } else {
      rowEndTimes[rowIndex] = block.visibleEnd.getTime();
    }
    return { ...block, rowIndex: Math.min(rowIndex, MAXIMUM_ROWS_PER_LANE - 1) };
  });

  const withOverlapFlags = packed.map((block) => ({
    ...block,
    overlapsAnother: packed.some(
      (other) =>
        other.bookingId !== block.bookingId &&
        timePeriodsOverlap(block.visibleStart, block.visibleEnd, other.visibleStart, other.visibleEnd)
    )
  }));

  return {
    blocks: withOverlapFlags,
    rowCount: Math.min(Math.max(rowEndTimes.length, 1), MAXIMUM_ROWS_PER_LANE),
    hasOverlap: withOverlapFlags.some((block) => block.overlapsAnother)
  };
};

/**
 * Computes the stretches of a lane that carry no booking at all.
 * @param {Array<Object>} blocks - Every block occupying the lane, inherited ones included
 * @param {Object} timelineWindow - A window from createTimelineWindow
 * @returns {Array<{start: Date, end: Date, lengthInMilliseconds: number}>} Free stretches in order
 */
export const computeFreeIntervals = (blocks, timelineWindow) => {
  const windowEnd = timelineWindow.end.getTime();
  const busy = blocks
    .map((block) => ({ start: block.visibleStart.getTime(), end: block.visibleEnd.getTime() }))
    .sort((first, second) => first.start - second.start);

  const free = [];
  let cursor = timelineWindow.start.getTime();

  busy.forEach((interval) => {
    if (interval.start > cursor) free.push({ start: cursor, end: interval.start });
    cursor = Math.max(cursor, interval.end);
  });
  if (cursor < windowEnd) free.push({ start: cursor, end: windowEnd });

  return free.map((interval) => ({
    start: new Date(interval.start),
    end: new Date(interval.end),
    lengthInMilliseconds: interval.end - interval.start
  }));
};

/**
 * Picks the longest free stretch, used for the lane summary and its spoken label.
 * @param {Array<Object>} freeIntervals - Intervals from computeFreeIntervals
 * @returns {Object|null} The longest stretch, or null when the lane is fully booked
 */
export const findLongestFreeInterval = (freeIntervals) =>
  freeIntervals.reduce(
    (longest, interval) =>
      !longest || interval.lengthInMilliseconds > longest.lengthInMilliseconds ? interval : longest,
    null
  );

/**
 * Builds the booking slot opened when someone clicks empty space in a lane.
 * @param {Object} timelineWindow - A window from createTimelineWindow
 * @param {number} percent - Where along the lane the click landed
 * @param {Object} resource - The resource owning the lane
 * @returns {{start: Date, end: Date, resourceId: number, action: string}} The slot
 */
export const createSlotFromPercent = (timelineWindow, percent, resource) => {
  const instant = moment(computeInstantForPercent(timelineWindow, percent));
  const snapMinutes = SNAP_MINUTES_BY_SPAN[timelineWindow.span] || DEFAULT_BOOKING_LENGTH_IN_MINUTES;

  const start =
    timelineWindow.span === TIMELINE_SPAN_MONTH
      ? instant.startOf('day').hour(DEFAULT_START_HOUR_FOR_DAY_SIZED_COLUMNS)
      : instant.startOf('hour').add(Math.floor(instant.minute() / snapMinutes) * snapMinutes, 'minutes');

  return {
    start: start.toDate(),
    end: start.clone().add(DEFAULT_BOOKING_LENGTH_IN_MINUTES, 'minutes').toDate(),
    resourceId: resource.id,
    action: 'click'
  };
};

const snapDown = (instant, snapMinutes) =>
  instant.clone().startOf('hour').add(Math.floor(instant.minute() / snapMinutes) * snapMinutes, 'minutes');

/**
 * Turns a range dragged across a lane into a booking slot.
 * The range may be dragged in either direction. In the day and week views the edges
 * snap outwards to the view's step (15 minutes or an hour); in the month view the
 * slot covers whole days. The slot is never shorter than one step.
 * @param {Object} timelineWindow - A window from createTimelineWindow
 * @param {number} firstPercent - Where the drag started, as a percentage of the window width
 * @param {number} secondPercent - Where the pointer is now, as a percentage of the window width
 * @param {Object} resource - The resource whose lane was dragged across
 * @returns {{start: Date, end: Date, resourceId: number, action: string}} The slot
 */
export const createSlotFromPercentRange = (timelineWindow, firstPercent, secondPercent, resource) => {
  const earlier = moment(computeInstantForPercent(timelineWindow, Math.min(firstPercent, secondPercent)));
  const later = moment(computeInstantForPercent(timelineWindow, Math.max(firstPercent, secondPercent)));

  if (timelineWindow.span === TIMELINE_SPAN_MONTH) {
    return {
      start: earlier.clone().startOf('day').toDate(),
      end: later.clone().startOf('day').add(1, 'day').toDate(),
      resourceId: resource.id,
      action: 'select'
    };
  }

  const snapMinutes = SNAP_MINUTES_BY_SPAN[timelineWindow.span] || DEFAULT_BOOKING_LENGTH_IN_MINUTES;
  const start = snapDown(earlier, snapMinutes);
  const snappedLater = snapDown(later, snapMinutes);
  const end = snappedLater.isBefore(later) ? snappedLater.add(snapMinutes, 'minutes') : snappedLater;

  return {
    start: start.toDate(),
    end: end.isAfter(start) ? end.toDate() : start.clone().add(snapMinutes, 'minutes').toDate(),
    resourceId: resource.id,
    action: 'select'
  };
};

const resolveTypeName = (resource, typesById, fallbackName) => {
  const declaredType = typesById.get(resource.typeId);
  return resource.typeName || (declaredType && declaredType.name) || fallbackName;
};

const orderResourcesForDisplay = (groupResources) => {
  const identifiersInGroup = new Set(groupResources.map((resource) => resource.id));
  const childrenByParent = new Map();

  groupResources.forEach((resource) => {
    if (resource.parentId && identifiersInGroup.has(resource.parentId)) {
      const siblings = childrenByParent.get(resource.parentId) || [];
      siblings.push(resource);
      childrenByParent.set(resource.parentId, siblings);
    }
  });

  const ordered = [];
  const alreadyPlaced = new Set();

  const place = (resource, depth) => {
    if (alreadyPlaced.has(resource.id)) return;
    alreadyPlaced.add(resource.id);
    ordered.push({ resource, depth });
    (childrenByParent.get(resource.id) || [])
      .sort(compareByName)
      .forEach((child) => place(child, depth + 1));
  };

  groupResources
    .filter((resource) => !resource.parentId || !identifiersInGroup.has(resource.parentId))
    .sort(compareByName)
    .forEach((root) => place(root, 0));

  groupResources.forEach((resource) => place(resource, 0));

  return ordered;
};

/**
 * Builds the type-grouped lanes the timeline renders.
 * Lanes come from the resource list rather than from the bookings, so a resource
 * with nothing booked still gets a lane. An empty lane is the answer to "when is
 * this free", not clutter to be hidden.
 * @param {Object} input - Everything needed to lay the lanes out
 * @param {Array<Object>} input.resources - Resources to show, already filtered by the caller
 * @param {Array<Object>} input.events - Bookings whose start and end are Date objects
 * @param {Object} input.timelineWindow - A window from createTimelineWindow
 * @param {Array<Object>} [input.resourceTypes] - Types used when a resource carries no typeName
 * @param {Array<Object>} [input.allResources] - Every resource, used to follow parent and child links
 * @param {Array<string>} [input.declaredTypeOrder] - Type names to show first, in this order
 * @param {string} [input.fallbackTypeName] - Label used when no type can be resolved
 * @returns {Array<Object>} Groups, each holding its ordered lanes
 */
export const buildTimelineLanes = ({
  resources = [],
  events = [],
  timelineWindow,
  resourceTypes = [],
  allResources = null,
  declaredTypeOrder = [],
  fallbackTypeName = 'Other'
}) => {
  const typesById = new Map(resourceTypes.map((type) => [type.id, type]));
  const everyResource = allResources || resources;

  const eventsByResourceId = new Map();
  events.forEach((event) => {
    const bucket = eventsByResourceId.get(event.resourceId) || [];
    bucket.push(event);
    eventsByResourceId.set(event.resourceId, bucket);
  });

  const groupsByName = new Map();
  resources.forEach((resource) => {
    const typeName = resolveTypeName(resource, typesById, fallbackTypeName);
    const existing = groupsByName.get(typeName);
    if (existing) {
      existing.resources.push(resource);
      return;
    }
    groupsByName.set(typeName, { typeName, resources: [resource] });
  });

  const rankOf = (group) => {
    const declaredIndex = declaredTypeOrder.indexOf(group.typeName);
    return declaredIndex === -1 ? declaredTypeOrder.length : declaredIndex;
  };

  return [...groupsByName.values()]
    .sort((first, second) => {
      const rankDifference = rankOf(first) - rankOf(second);
      if (rankDifference !== 0) return rankDifference;
      return first.typeName.localeCompare(second.typeName, undefined, { sensitivity: 'base' });
    })
    .map((group) => {
      const lanes = orderResourcesForDisplay(group.resources).map(({ resource, depth }) => {
        const ownBlocks = (eventsByResourceId.get(resource.id) || [])
          .map((event) => positionBookingInWindow(event, timelineWindow))
          .filter(Boolean);

        const inheritedBlocks = findLinkedResourceIds(resource, everyResource)
          .flatMap((identifier) => eventsByResourceId.get(identifier) || [])
          .map((event) => positionBookingInWindow(event, timelineWindow))
          .filter(Boolean);

        const packed = assignBlockRows(ownBlocks);
        const freeIntervals = computeFreeIntervals(
          [...packed.blocks, ...inheritedBlocks],
          timelineWindow
        );
        const windowLength = timelineWindow.end.getTime() - timelineWindow.start.getTime();
        const freeLength = freeIntervals.reduce(
          (total, interval) => total + interval.lengthInMilliseconds,
          0
        );

        return {
          laneId: `timeline-lane-${resource.id}`,
          resource,
          depth: Math.min(depth, 2),
          typeName: group.typeName,
          blocks: packed.blocks,
          inheritedBlocks,
          rowCount: packed.rowCount,
          hasOverlap: packed.hasOverlap,
          bookingCount: ownBlocks.length,
          freePercent: roundPercent(windowLength > 0 ? (freeLength / windowLength) * 100 : 100),
          freeIntervals,
          longestFreeInterval: findLongestFreeInterval(freeIntervals)
        };
      });

      return {
        typeName: group.typeName,
        laneCount: lanes.length,
        bookedLaneCount: lanes.filter((lane) => lane.bookingCount > 0).length,
        lanes
      };
    });
};
