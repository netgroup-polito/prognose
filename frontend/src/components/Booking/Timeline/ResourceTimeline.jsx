import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Text, useMantineTheme } from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';
import TimelineScale from './TimelineScale';
import TimelineLane from './TimelineLane';
import classes from './Timeline.module.css';
import {
  GROUP_HEADER_HEIGHT_IN_PIXELS,
  NARROW_RAIL_WIDTH_IN_PIXELS,
  RAIL_WIDTH_IN_PIXELS,
  buildTimeColumns,
  buildTimelineLanes,
  computeInstantPercent,
  computeTrackMinimumWidth,
  createSlotFromPercent
} from './timelineLayout';

const TRACK_FOCUS_INDEX = -1;

const buildFocusKey = (laneIndex, blockIndex) => `${laneIndex}:${blockIndex}`;

const ResourceTimeline = ({
  resources,
  allResources,
  events,
  resourceTypes,
  timelineWindow,
  currentUserId,
  highlightedBookingId,
  declaredTypeOrder,
  showGroupHeadings,
  onSelectBooking,
  onSelectEmptySlot
}) => {
  const { t } = useTranslation();
  const theme = useMantineTheme();
  const isNarrowViewport = useMediaQuery(`(max-width: ${theme.breakpoints.xs})`);

  const blockElements = useRef(new Map());
  const shouldMoveFocus = useRef(false);
  const [focusedPosition, setFocusedPosition] = useState({ laneIndex: 0, blockIndex: 0 });

  const columns = useMemo(() => buildTimeColumns(timelineWindow), [timelineWindow]);

  const trackMinimumWidth = useMemo(
    () => computeTrackMinimumWidth(timelineWindow, columns.length),
    [timelineWindow, columns.length]
  );

  const groups = useMemo(
    () =>
      buildTimelineLanes({
        resources,
        allResources,
        events,
        resourceTypes,
        timelineWindow,
        declaredTypeOrder,
        fallbackTypeName: t('timeline.otherType')
      }),
    [resources, allResources, events, resourceTypes, timelineWindow, declaredTypeOrder, t]
  );

  const flatLanes = useMemo(() => groups.flatMap((group) => group.lanes), [groups]);

  const nowPercent = useMemo(() => {
    const now = Date.now();
    if (now < timelineWindow.start.getTime() || now >= timelineWindow.end.getTime()) return null;
    return computeInstantPercent(timelineWindow, now);
  }, [timelineWindow]);

  const registerBlockRef = useCallback((laneIndex, blockIndex, element) => {
    const key = buildFocusKey(laneIndex, blockIndex);
    if (element) {
      blockElements.current.set(key, element);
    } else {
      blockElements.current.delete(key);
    }
  }, []);

  useEffect(() => {
    if (!shouldMoveFocus.current) return;
    shouldMoveFocus.current = false;
    const element = blockElements.current.get(
      buildFocusKey(focusedPosition.laneIndex, focusedPosition.blockIndex)
    );
    if (element) {
      element.focus();
      element.scrollIntoView({ block: 'nearest', inline: 'nearest' });
    }
  }, [focusedPosition]);

  const moveFocusTo = useCallback((laneIndex, blockIndex) => {
    shouldMoveFocus.current = true;
    setFocusedPosition({ laneIndex, blockIndex });
  }, []);

  const moveToLane = useCallback(
    (targetLaneIndex) => {
      const targetLane = flatLanes[targetLaneIndex];
      if (!targetLane) return;
      if (targetLane.blocks.length === 0) {
        moveFocusTo(targetLaneIndex, TRACK_FOCUS_INDEX);
        return;
      }
      const currentLane = flatLanes[focusedPosition.laneIndex];
      const currentBlock = currentLane && currentLane.blocks[focusedPosition.blockIndex];
      const anchorTime = currentBlock
        ? currentBlock.visibleStart.getTime()
        : timelineWindow.start.getTime();

      let nearestIndex = 0;
      let nearestDistance = Number.POSITIVE_INFINITY;
      targetLane.blocks.forEach((block, index) => {
        const distance = Math.abs(block.visibleStart.getTime() - anchorTime);
        if (distance < nearestDistance) {
          nearestDistance = distance;
          nearestIndex = index;
        }
      });
      moveFocusTo(targetLaneIndex, nearestIndex);
    },
    [flatLanes, focusedPosition, moveFocusTo, timelineWindow]
  );

  const handleKeyDown = useCallback(
    (keyboardEvent) => {
      const { laneIndex, blockIndex } = focusedPosition;
      const lane = flatLanes[laneIndex];
      if (!lane) return;

      if (keyboardEvent.key === 'ArrowDown') {
        keyboardEvent.preventDefault();
        moveToLane(Math.min(laneIndex + 1, flatLanes.length - 1));
        return;
      }
      if (keyboardEvent.key === 'ArrowUp') {
        keyboardEvent.preventDefault();
        moveToLane(Math.max(laneIndex - 1, 0));
        return;
      }
      if (keyboardEvent.key === 'ArrowRight' && lane.blocks.length > 0) {
        keyboardEvent.preventDefault();
        moveFocusTo(laneIndex, Math.min(blockIndex + 1, lane.blocks.length - 1));
        return;
      }
      if (keyboardEvent.key === 'ArrowLeft' && lane.blocks.length > 0) {
        keyboardEvent.preventDefault();
        moveFocusTo(laneIndex, Math.max(blockIndex - 1, 0));
        return;
      }
      if (keyboardEvent.key === 'Home' && lane.blocks.length > 0) {
        keyboardEvent.preventDefault();
        moveFocusTo(laneIndex, 0);
        return;
      }
      if (keyboardEvent.key === 'End' && lane.blocks.length > 0) {
        keyboardEvent.preventDefault();
        moveFocusTo(laneIndex, lane.blocks.length - 1);
        return;
      }
      if ((keyboardEvent.key === 'Enter' || keyboardEvent.key === ' ') && blockIndex === TRACK_FOCUS_INDEX) {
        keyboardEvent.preventDefault();
        const target = lane.longestFreeInterval ? lane.longestFreeInterval.start : timelineWindow.start;
        onSelectEmptySlot(
          createSlotFromPercent(
            timelineWindow,
            computeInstantPercent(timelineWindow, target),
            lane.resource
          )
        );
      }
    },
    [flatLanes, focusedPosition, moveFocusTo, moveToLane, onSelectEmptySlot, timelineWindow]
  );

  const scaleTrack = useRef(null);

  const alignScaleWithLanes = useCallback((scrollEvent) => {
    if (scaleTrack.current) {
      scaleTrack.current.style.transform = `translateX(-${scrollEvent.currentTarget.scrollLeft}px)`;
    }
  }, []);

  const railWidth = isNarrowViewport ? NARROW_RAIL_WIDTH_IN_PIXELS : RAIL_WIDTH_IN_PIXELS;
  const rowTemplate = `${railWidth}px minmax(${trackMinimumWidth}px, 1fr)`;

  if (flatLanes.length === 0) {
    return (
      <div className={classes.emptyState}>
        <Text>{t('timeline.noResources')}</Text>
        <Text size="sm" className={classes.emptyStateHint}>
          {t('timeline.noResourcesHint')}
        </Text>
      </div>
    );
  }

  let laneIndexAcrossGroups = -1;

  return (
    <div
      role="grid"
      aria-label={t('timeline.gridLabel', { count: flatLanes.length })}
      aria-rowcount={flatLanes.length}
      onKeyDown={handleKeyDown}
      className={classes.grid}
    >
      <TimelineScale
        columns={columns}
        railWidth={railWidth}
        trackMinimumWidth={trackMinimumWidth}
        railLabel={t('timeline.resourceColumn')}
        nowPercent={nowPercent}
        trackRef={scaleTrack}
      />

      <div onScroll={alignScaleWithLanes} className={classes.laneScroller}>
        <div style={{ minWidth: railWidth + trackMinimumWidth }}>
          {groups.map((group) => (
            <div key={group.typeName}>
              {showGroupHeadings && (
                <div role="row" className={classes.groupHeading} style={{ height: GROUP_HEADER_HEIGHT_IN_PIXELS }}>
                  <div className={classes.groupHeadingText}>
                    <span className={classes.groupName}>{group.typeName}</span>
                    <span className={classes.groupCount}>{group.laneCount}</span>
                  </div>
                </div>
              )}

              {group.lanes.map((lane) => {
                laneIndexAcrossGroups += 1;
                const laneIndex = laneIndexAcrossGroups;
                const isFocusedLane = focusedPosition.laneIndex === laneIndex;
                return (
                  <TimelineLane
                    key={lane.laneId}
                    lane={lane}
                    laneIndex={laneIndex}
                    columns={columns}
                    rowTemplate={rowTemplate}
                    timelineWindow={timelineWindow}
                    currentUserId={currentUserId}
                    nowPercent={nowPercent}
                    highlightedBookingId={highlightedBookingId}
                    focusedBlockIndex={isFocusedLane ? focusedPosition.blockIndex : null}
                    isFocusedLane={isFocusedLane}
                    registerBlockRef={registerBlockRef}
                    onSelectBooking={onSelectBooking}
                    onSelectEmptySlot={onSelectEmptySlot}
                    onBlockFocused={(focusedLane, focusedBlock) =>
                      setFocusedPosition({ laneIndex: focusedLane, blockIndex: focusedBlock })
                    }
                  />
                );
              })}
            </div>
          ))}
        </div>
      </div>
    </div>
  );
};

export default ResourceTimeline;
