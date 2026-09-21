import React from 'react';
import { SCALE_HEIGHT_IN_PIXELS } from './timelineLayout';
import { joinClassNames } from '../../../utils/classNames';
import classes from './Timeline.module.css';

const TimelineScale = ({ columns, railWidth, trackMinimumWidth, railLabel, nowPercent, trackRef }) => (
  <div
    role="row"
    className={classes.scale}
    style={{ gridTemplateColumns: `${railWidth}px minmax(0, 1fr)`, height: SCALE_HEIGHT_IN_PIXELS }}
  >
    <div className={classes.scaleRail}>{railLabel}</div>

    <div aria-hidden="true" className={classes.scaleViewport}>
      <div ref={trackRef} className={classes.scaleTrack} style={{ minWidth: trackMinimumWidth }}>
        {columns.map((column) => (
          <div
            key={column.key}
            className={joinClassNames(
              classes.column,
              classes.scaleColumn,
              column.isMajor && classes.majorColumn,
              column.isToday && classes.todayColumn
            )}
            style={{ left: `${column.startPercent}%`, width: `${column.widthPercent}%` }}
          >
            {column.secondaryLabel && <span className={classes.scaleSecondaryLabel}>{column.secondaryLabel}</span>}
            <span className={classes.scalePrimaryLabel}>{column.primaryLabel}</span>
          </div>
        ))}

        {nowPercent !== null && <div className={classes.nowLine} style={{ left: `${nowPercent}%` }} />}
      </div>
    </div>
  </div>
);

export default TimelineScale;
