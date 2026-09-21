import React, { useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ActionIcon, Autocomplete, Button, Text, TextInput, Tooltip } from '@mantine/core';
import { IconChevronLeft, IconChevronRight } from '@tabler/icons-react';
import moment from 'moment';
import {
  TIMELINE_SPAN_DAY,
  TIMELINE_SPAN_MONTH,
  TIMELINE_SPAN_WEEK,
  buildTimeColumns,
  computeInstantPercent,
  createSlotFromPercent,
  createSlotFromPercentRange,
  positionBookingInWindow
} from '../Timeline/timelineLayout';
import classes from '../BookingForm.module.css';
import { describeDuration, formatBookingRange, formatTimelineWindowLabel, parseTimeOfDay } from '../../../utils/bookingTime';

const MINUTES_BETWEEN_TIME_SUGGESTIONS = 15;
const MILLISECONDS_PER_HOUR = 60 * 60 * 1000;
const MILLISECONDS_PER_DAY = 24 * MILLISECONDS_PER_HOUR;
const DRAG_THRESHOLD_IN_PIXELS = 4;

const TIME_SUGGESTIONS = Array.from({ length: (24 * 60) / MINUTES_BETWEEN_TIME_SUGGESTIONS }, (unused, index) =>
  moment()
    .startOf('day')
    .add(index * MINUTES_BETWEEN_TIME_SUGGESTIONS, 'minutes')
    .format('HH:mm')
);

const LENGTH_PRESETS = [
  { key: 'oneHour', amount: 1, unit: 'hours' },
  { key: 'fourHours', amount: 4, unit: 'hours' },
  { key: 'oneDay', amount: 1, unit: 'days' },
  { key: 'oneWeek', amount: 1, unit: 'weeks' }
];

const pickSpanForPeriod = (start, end) => {
  const length = end.getTime() - start.getTime();
  if (length <= MILLISECONDS_PER_DAY) return TIMELINE_SPAN_DAY;
  return length <= 7 * MILLISECONDS_PER_DAY ? TIMELINE_SPAN_WEEK : TIMELINE_SPAN_MONTH;
};

const readPercentUnderPointer = (pointerEvent, track) => {
  const bounds = track.getBoundingClientRect();
  return ((pointerEvent.clientX - bounds.left) / bounds.width) * 100;
};

const createLaneWindow = (span, reference) => {
  const start = moment.max(moment(reference).startOf('day'), moment().startOf('day'));
  return { span, start: start.toDate(), end: start.clone().add(1, span).toDate() };
};

const findNextQuarterHour = () => {
  const now = moment().seconds(0).milliseconds(0);
  const minutesPastQuarter = now.minute() % MINUTES_BETWEEN_TIME_SUGGESTIONS;
  return (minutesPastQuarter === 0 ? now : now.add(MINUTES_BETWEEN_TIME_SUGGESTIONS - minutesPastQuarter, 'minutes')).toDate();
};

const rotateToHour = (options, hourPrefix) => {
  const index = options.findIndex((option) => option.value.startsWith(hourPrefix));
  return index <= 0 ? options : [...options.slice(index), ...options.slice(0, index)];
};

const keepMatchingTimes = (formatted) => ({ options, search }) => {
  const typed = search.trim();
  if (!typed || typed === formatted) return rotateToHour(options, formatted.slice(0, 2));
  const padded = /^\d$/.test(typed) ? `0${typed}` : typed;
  return options.filter((option) => option.value.startsWith(typed) || option.value.startsWith(padded));
};

const TimeField = ({ value, onCommit, label, disabled, hasError, className }) => {
  const formatted = value ? moment(value).format('HH:mm') : '';
  const [text, setText] = useState(formatted);

  useEffect(() => {
    setText(formatted);
  }, [formatted]);

  const commit = (candidate) => {
    const time = parseTimeOfDay(candidate);
    if (!time || !value) {
      setText(formatted);
      return;
    }
    onCommit(moment(value).hours(time.hours).minutes(time.minutes).seconds(0).milliseconds(0).toDate());
  };

  return (
    <Autocomplete
      className={className}
      data={TIME_SUGGESTIONS}
      value={text}
      onChange={setText}
      onOptionSubmit={commit}
      onBlur={() => commit(text)}
      filter={keepMatchingTimes(formatted)}
      disabled={disabled}
      error={hasError}
      aria-label={label}
      inputMode="numeric"
      maxDropdownHeight={240}
    />
  );
};

const DateField = ({ value, onCommit, label, disabled, hasError, className }) => (
  <TextInput
    className={className}
    type="date"
    value={value ? moment(value).format('YYYY-MM-DD') : ''}
    onChange={(changeEvent) => {
      const day = moment(changeEvent.currentTarget.value, 'YYYY-MM-DD', true);
      if (!day.isValid() || !value) return;
      onCommit(moment(value).year(day.year()).month(day.month()).date(day.date()).toDate());
    }}
    disabled={disabled}
    error={hasError}
    aria-label={label}
  />
);

const PeriodPicker = ({
  start,
  end,
  onChange,
  resourceId,
  laneBookings,
  currentUserId,
  hasConflict,
  errors,
  disabled
}) => {
  const { t } = useTranslation();
  const hasValidPeriod = Boolean(start && end && end > start);
  const span = hasValidPeriod ? pickSpanForPeriod(start, end) : TIMELINE_SPAN_DAY;
  const [windowReference, setWindowReference] = useState(start || new Date());

  const timelineWindow = useMemo(() => createLaneWindow(span, windowReference), [span, windowReference]);

  const lastFollowedStart = useRef(start ? start.getTime() : null);

  useEffect(() => {
    if (!start || start.getTime() === lastFollowedStart.current) return;
    lastFollowedStart.current = start.getTime();
    if (start < timelineWindow.start || start >= timelineWindow.end) setWindowReference(start);
  }, [start, timelineWindow]);

  const columns = useMemo(() => buildTimeColumns(timelineWindow), [timelineWindow]);

  const blocks = useMemo(
    () =>
      laneBookings
        .map((booking) => positionBookingInWindow(booking, timelineWindow))
        .filter(Boolean)
        .map((block) => ({ ...block, isRelated: block.booking.resourceId !== resourceId })),
    [laneBookings, timelineWindow, resourceId]
  );

  const dragOrigin = useRef(null);
  const [draft, setDraft] = useState(null);

  const currentLength = hasValidPeriod ? end.getTime() - start.getTime() : MILLISECONDS_PER_HOUR;

  const handlePointerDown = (pointerEvent) => {
    if (disabled || pointerEvent.button !== 0) return;
    dragOrigin.current = {
      clientX: pointerEvent.clientX,
      percent: readPercentUnderPointer(pointerEvent, pointerEvent.currentTarget),
      pointerType: pointerEvent.pointerType,
      isDragging: false
    };
    if (pointerEvent.pointerType !== 'touch') pointerEvent.currentTarget.setPointerCapture(pointerEvent.pointerId);
  };

  const handlePointerMove = (pointerEvent) => {
    const origin = dragOrigin.current;
    if (!origin || origin.pointerType === 'touch') return;
    if (!origin.isDragging && Math.abs(pointerEvent.clientX - origin.clientX) < DRAG_THRESHOLD_IN_PIXELS) return;
    origin.isDragging = true;
    setDraft(
      createSlotFromPercentRange(
        timelineWindow,
        origin.percent,
        readPercentUnderPointer(pointerEvent, pointerEvent.currentTarget),
        { id: resourceId }
      )
    );
  };

  const handlePointerUp = (pointerEvent) => {
    const origin = dragOrigin.current;
    dragOrigin.current = null;
    setDraft(null);
    if (!origin) return;
    if (origin.isDragging) {
      const slot = createSlotFromPercentRange(
        timelineWindow,
        origin.percent,
        readPercentUnderPointer(pointerEvent, pointerEvent.currentTarget),
        { id: resourceId }
      );
      if (slot.end.getTime() <= Date.now()) return;
      const draggedStart = slot.start.getTime() < Date.now() ? findNextQuarterHour() : slot.start;
      onChange(draggedStart, slot.end > draggedStart ? slot.end : new Date(draggedStart.getTime() + MILLISECONDS_PER_HOUR));
      return;
    }
    const clickedStart = createSlotFromPercent(timelineWindow, origin.percent, { id: resourceId }).start;
    const nextStart = clickedStart.getTime() < Date.now() ? findNextQuarterHour() : clickedStart;
    onChange(nextStart, new Date(nextStart.getTime() + currentLength));
  };

  const cancelDrag = () => {
    dragOrigin.current = null;
    setDraft(null);
  };

  const commitStart = (nextStart) => onChange(nextStart, new Date(nextStart.getTime() + currentLength));
  const commitEnd = (nextEnd) => onChange(start, nextEnd);

  const shownPeriod = draft || (hasValidPeriod ? { start, end } : null);
  const shownStartPercent = shownPeriod ? computeInstantPercent(timelineWindow, shownPeriod.start) : 0;
  const shownEndPercent = shownPeriod ? computeInstantPercent(timelineWindow, shownPeriod.end) : 0;
  const nowPercent =
    Date.now() >= timelineWindow.start.getTime() && Date.now() < timelineWindow.end.getTime()
      ? computeInstantPercent(timelineWindow, Date.now())
      : null;

  const isColumnLabelled = (column, index) => {
    if (span === TIMELINE_SPAN_DAY) return index % 3 === 0;
    if (span === TIMELINE_SPAN_MONTH) return index === 0 || column.isMajor;
    return true;
  };

  const describeColumn = (column) =>
    span === TIMELINE_SPAN_DAY ? column.primaryLabel : `${column.secondaryLabel} ${column.primaryLabel}`;

  const shiftWindow = (direction) =>
    setWindowReference(moment(timelineWindow.start).add(direction, span).toDate());

  const isShowingToday = timelineWindow.start.getTime() <= moment().startOf('day').valueOf();

  const describeBlockOwner = (block) => {
    if (block.isRelated) return 'related';
    return block.booking.userId === currentUserId ? 'mine' : 'others';
  };

  const describeBlockLabel = (block) => {
    if (block.isRelated) return block.booking.resourceName;
    if (block.booking.userId === currentUserId) return t('timeline.you');
    return block.booking.userName || t('timeline.unknownUser');
  };

  return (
    <div className={classes.period}>
      <div className={classes.miniTimeline}>
        <div className={classes.miniTimelineHeader}>
          <Tooltip label={t('bookingForm.showEarlier')} disabled={isShowingToday}>
            <ActionIcon
              variant="subtle"
              color="gray"
              onClick={() => shiftWindow(-1)}
              disabled={isShowingToday}
              aria-label={t('bookingForm.showEarlier')}
            >
              <IconChevronLeft size={18} />
            </ActionIcon>
          </Tooltip>
          <span className={classes.miniTimelineTitle}>
            {formatTimelineWindowLabel(
              span === TIMELINE_SPAN_MONTH ? { ...timelineWindow, span: TIMELINE_SPAN_WEEK } : timelineWindow
            )}
          </span>
          <Tooltip label={t('bookingForm.showLater')}>
            <ActionIcon variant="subtle" color="gray" onClick={() => shiftWindow(1)} aria-label={t('bookingForm.showLater')}>
              <IconChevronRight size={18} />
            </ActionIcon>
          </Tooltip>
        </div>

        <div aria-hidden="true" className={classes.miniScale}>
          {columns.map((column, index) =>
            isColumnLabelled(column, index) ? (
              <span
                key={column.key}
                className={column.isToday ? `${classes.miniScaleLabel} ${classes.miniScaleToday}` : classes.miniScaleLabel}
                style={{ left: `${column.startPercent}%` }}
              >
                {describeColumn(column)}
              </span>
            ) : null
          )}
        </div>

        <div
          onPointerDown={handlePointerDown}
          onPointerMove={handlePointerMove}
          onPointerUp={handlePointerUp}
          onPointerCancel={cancelDrag}
          aria-label={t('bookingForm.laneHint')}
          data-disabled={disabled || undefined}
          className={classes.miniLane}
        >
          {columns.map((column) => (
            <div
              key={column.key}
              className={classes.miniColumn}
              data-major={column.isMajor || undefined}
              data-outside-hours={column.isOutsideWorkingHours || undefined}
              style={{ left: `${column.startPercent}%`, width: `${column.widthPercent}%` }}
            />
          ))}

          {nowPercent !== null && <div className={classes.miniPast} style={{ width: `${nowPercent}%` }} />}

          {blocks.map((block) => (
            <div
              key={block.bookingId}
              className={classes.miniBlock}
              data-owner={describeBlockOwner(block)}
              style={{ left: `${block.startPercent}%`, width: `${block.widthPercent}%` }}
            >
              {describeBlockLabel(block)}
            </div>
          ))}

          {shownPeriod && (
            <div
              className={classes.miniSelection}
              data-conflict={(hasConflict && !draft) || undefined}
              style={{
                left: `${shownStartPercent}%`,
                width: `${Math.max(shownEndPercent - shownStartPercent, 0.4)}%`
              }}
            />
          )}

          {nowPercent !== null && <div className={classes.miniNowLine} style={{ left: `${nowPercent}%` }} />}
        </div>

        <p className={classes.miniCaption}>
          {draft
            ? formatBookingRange(draft.start, draft.end)
            : resourceId
            ? t('bookingForm.laneHint')
            : t('bookingForm.laneWithoutResource')}
        </p>
      </div>

      <div className={classes.periodFields}>
        <div className={classes.periodGroup}>
          <Text size="sm" c="dimmed" className={classes.periodLabel}>
            {t('bookingForm.starts')}
          </Text>
          <DateField
            className={classes.periodDate}
            value={start}
            onCommit={commitStart}
            label={t('bookingForm.startDate')}
            disabled={disabled}
            hasError={Boolean(errors.start)}
          />
          <TimeField
            className={classes.periodTime}
            value={start}
            onCommit={commitStart}
            label={t('bookingForm.startTime')}
            disabled={disabled}
            hasError={Boolean(errors.start)}
          />
        </div>

        <div className={classes.periodGroup}>
          <Text size="sm" c="dimmed" className={classes.periodLabel}>
            {t('bookingForm.ends')}
          </Text>
          <DateField
            className={classes.periodDate}
            value={end}
            onCommit={commitEnd}
            label={t('bookingForm.endDate')}
            disabled={disabled}
            hasError={Boolean(errors.end)}
          />
          <TimeField
            className={classes.periodTime}
            value={end}
            onCommit={commitEnd}
            label={t('bookingForm.endTime')}
            disabled={disabled}
            hasError={Boolean(errors.end)}
          />
        </div>
      </div>

      {(errors.start || errors.end) && (
        <Text size="sm" c="red">
          {errors.start || errors.end}
        </Text>
      )}

      <div className={classes.presets}>
        {LENGTH_PRESETS.map((preset) => {
          const presetEnd = start ? moment(start).add(preset.amount, preset.unit).toDate() : null;
          const isSelected = Boolean(presetEnd && end && presetEnd.getTime() === end.getTime());
          return (
            <Button
              key={preset.key}
              radius="xl"
              size="compact-sm"
              variant={isSelected ? 'filled' : 'default'}
              aria-pressed={isSelected}
              onClick={() => start && onChange(start, presetEnd)}
              disabled={disabled || !start}
            >
              {t(`bookingForm.lengthPresets.${preset.key}`)}
            </Button>
          );
        })}
        {hasValidPeriod && (
          <Text size="sm" c="dimmed" ml={4}>
            {t('bookingForm.lengthSummary', { duration: describeDuration(end.getTime() - start.getTime(), t) })}
          </Text>
        )}
      </div>
    </div>
  );
};

export default PeriodPicker;
