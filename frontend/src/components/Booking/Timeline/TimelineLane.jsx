import React, { useCallback, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Tooltip } from '@mantine/core';
import { IconAlertTriangle, IconBan, IconTool } from '@tabler/icons-react';
import moment from 'moment';
import BookingBlock from './BookingBlock';
import { ResourceStatus } from '../../../services/resourceService';
import { formatDate } from '../../../utils/dateUtils';
import { joinClassNames } from '../../../utils/classNames';
import classes from './Timeline.module.css';
import {
  LANE_HEIGHT_IN_PIXELS,
  TIMELINE_SPAN_MONTH,
  computeInstantPercent,
  createSlotFromPercent,
  createSlotFromPercentRange
} from './timelineLayout';

const EMPTY_LANE_FOCUS_INDEX = -1;
const DRAG_THRESHOLD_IN_PIXELS = 4;
const STATUS_ICON_SIZE = 18;

const readPercentUnderPointer = (pointerEvent, track) => {
  const bounds = track.getBoundingClientRect();
  return ((pointerEvent.clientX - bounds.left) / bounds.width) * 100;
};

const describeSelection = (slot, span) => {
  const start = moment(slot.start);
  const end = moment(slot.end);
  if (span === TIMELINE_SPAN_MONTH) {
    const lastDay = end.clone().subtract(1, 'day');
    return start.isSame(lastDay, 'day')
      ? start.format('D MMM')
      : `${start.format('D MMM')} – ${lastDay.format('D MMM')}`;
  }
  return start.isSame(end, 'day')
    ? `${start.format('HH:mm')}–${end.format('HH:mm')}`
    : `${start.format('ddd HH:mm')} – ${end.format('ddd HH:mm')}`;
};

const TimelineLane = ({
  lane,
  laneIndex,
  columns,
  rowTemplate,
  timelineWindow,
  currentUserId,
  nowPercent,
  highlightedBookingId,
  focusedBlockIndex,
  isFocusedLane,
  registerBlockRef,
  onSelectBooking,
  onSelectEmptySlot,
  onBlockFocused
}) => {
  const { t } = useTranslation();
  const { resource } = lane;
  const isUnderMaintenance = resource.status === ResourceStatus.MAINTENANCE;
  const isUnavailable = resource.status === ResourceStatus.UNAVAILABLE;
  const hasNoBookings = lane.blocks.length === 0;

  const dragOrigin = useRef(null);
  const [selectionDraft, setSelectionDraft] = useState(null);

  const handleTrackPointerDown = useCallback(
    (pointerEvent) => {
      if (isUnavailable || pointerEvent.button !== 0 || pointerEvent.target !== pointerEvent.currentTarget) return;
      dragOrigin.current = {
        clientX: pointerEvent.clientX,
        percent: readPercentUnderPointer(pointerEvent, pointerEvent.currentTarget),
        pointerType: pointerEvent.pointerType,
        isDragging: false
      };
      if (pointerEvent.pointerType !== 'touch') {
        pointerEvent.currentTarget.setPointerCapture(pointerEvent.pointerId);
      }
    },
    [isUnavailable]
  );

  const handleTrackPointerMove = useCallback(
    (pointerEvent) => {
      const origin = dragOrigin.current;
      if (!origin || origin.pointerType === 'touch') return;
      if (!origin.isDragging && Math.abs(pointerEvent.clientX - origin.clientX) < DRAG_THRESHOLD_IN_PIXELS) return;
      origin.isDragging = true;
      setSelectionDraft(
        createSlotFromPercentRange(
          timelineWindow,
          origin.percent,
          readPercentUnderPointer(pointerEvent, pointerEvent.currentTarget),
          resource
        )
      );
    },
    [resource, timelineWindow]
  );

  const handleTrackPointerUp = useCallback(
    (pointerEvent) => {
      const origin = dragOrigin.current;
      dragOrigin.current = null;
      setSelectionDraft(null);
      if (!origin) return;
      onSelectEmptySlot(
        origin.isDragging
          ? createSlotFromPercentRange(
              timelineWindow,
              origin.percent,
              readPercentUnderPointer(pointerEvent, pointerEvent.currentTarget),
              resource
            )
          : createSlotFromPercent(timelineWindow, origin.percent, resource)
      );
    },
    [onSelectEmptySlot, resource, timelineWindow]
  );

  const cancelDrag = useCallback(() => {
    dragOrigin.current = null;
    setSelectionDraft(null);
  }, []);

  const availabilitySummary = lane.longestFreeInterval
    ? t('timeline.freeFromTo', {
        from: formatDate(lane.longestFreeInterval.start, 'ddd HH:mm'),
        to: formatDate(lane.longestFreeInterval.end, 'ddd HH:mm')
      })
    : t('timeline.fullyBooked');

  const statusLabel = t(`timeline.status.${resource.status.toLowerCase()}`, resource.status);

  const draftStartPercent = selectionDraft ? computeInstantPercent(timelineWindow, selectionDraft.start) : 0;
  const draftEndPercent = selectionDraft ? computeInstantPercent(timelineWindow, selectionDraft.end) : 0;

  return (
    <div
      role="row"
      aria-label={t('timeline.laneLabel', {
        name: resource.name,
        type: lane.typeName,
        status: statusLabel,
        summary: availabilitySummary
      })}
      className={classes.lane}
      style={{ gridTemplateColumns: rowTemplate, height: LANE_HEIGHT_IN_PIXELS }}
    >
      <div className={classes.laneRail} style={{ '--lane-depth': lane.depth }}>
        <span className={classes.laneName} title={resource.name}>
          {resource.name}
        </span>
        {isUnderMaintenance && (
          <Tooltip label={t('timeline.maintenanceExplanation')} multiline maw={320}>
            <IconTool
              role="img"
              aria-label={t('timeline.status.maintenance')}
              size={STATUS_ICON_SIZE}
              className={classes.downIcon}
            />
          </Tooltip>
        )}
        {isUnavailable && (
          <Tooltip label={t('timeline.unavailableExplanation')} multiline maw={320}>
            <IconBan
              role="img"
              aria-label={t('timeline.status.unavailable')}
              size={STATUS_ICON_SIZE}
              className={classes.unavailableIcon}
            />
          </Tooltip>
        )}
        {lane.hasOverlap && (
          <Tooltip label={t('timeline.overlapWarning')} multiline maw={320}>
            <IconAlertTriangle
              role="img"
              aria-label={t('timeline.overlapWarning')}
              size={STATUS_ICON_SIZE}
              className={classes.downIcon}
            />
          </Tooltip>
        )}
      </div>

      <div
        ref={
          hasNoBookings ? (element) => registerBlockRef(laneIndex, EMPTY_LANE_FOCUS_INDEX, element) : undefined
        }
        role={hasNoBookings ? 'gridcell' : undefined}
        tabIndex={hasNoBookings && isFocusedLane ? 0 : -1}
        aria-label={hasNoBookings ? t('timeline.emptyLaneLabel', { name: resource.name }) : undefined}
        onFocus={hasNoBookings ? () => onBlockFocused(laneIndex, EMPTY_LANE_FOCUS_INDEX) : undefined}
        onPointerDown={handleTrackPointerDown}
        onPointerMove={handleTrackPointerMove}
        onPointerUp={handleTrackPointerUp}
        onPointerCancel={cancelDrag}
        onLostPointerCapture={selectionDraft ? cancelDrag : undefined}
        className={joinClassNames(
          classes.track,
          isUnderMaintenance && classes.maintenanceTrack,
          isUnavailable && classes.unavailableTrack
        )}
      >
        {columns.map((column) => (
          <div
            key={column.key}
            aria-hidden="true"
            className={joinClassNames(
              classes.column,
              column.isMajor && classes.majorColumn,
              column.isOutsideWorkingHours && classes.outsideHoursColumn
            )}
            style={{ left: `${column.startPercent}%`, width: `${column.widthPercent}%` }}
          />
        ))}

        {lane.inheritedBlocks.map((block) => (
          <Tooltip key={`inherited-${block.bookingId}`} label={t('timeline.inheritedBooking')}>
            <div
              aria-hidden="true"
              className={classes.inheritedBlock}
              style={{ left: `${block.startPercent}%`, width: `${block.widthPercent}%` }}
            />
          </Tooltip>
        ))}

        {lane.blocks.map((block, blockIndex) => (
          <BookingBlock
            key={block.bookingId}
            ref={(element) => registerBlockRef(laneIndex, blockIndex, element)}
            block={block}
            laneRowCount={lane.rowCount}
            laneHeight={LANE_HEIGHT_IN_PIXELS}
            isOwnBooking={block.booking.userId === currentUserId}
            isHighlighted={block.bookingId === highlightedBookingId}
            isFocusable={blockIndex === focusedBlockIndex}
            onSelect={onSelectBooking}
            onFocus={() => onBlockFocused(laneIndex, blockIndex)}
          />
        ))}

        {selectionDraft && (
          <div
            aria-hidden="true"
            className={classes.selectionDraft}
            style={{
              left: `${draftStartPercent}%`,
              width: `${Math.max(draftEndPercent - draftStartPercent, 0)}%`
            }}
          >
            {describeSelection(selectionDraft, timelineWindow.span)}
          </div>
        )}

        {nowPercent !== null && (
          <div aria-hidden="true" className={classes.nowLine} style={{ left: `${nowPercent}%` }} />
        )}
      </div>
    </div>
  );
};

export default TimelineLane;
