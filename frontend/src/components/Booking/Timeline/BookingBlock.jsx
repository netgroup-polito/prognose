import React, { forwardRef } from 'react';
import { useTranslation } from 'react-i18next';
import { Tooltip, UnstyledButton } from '@mantine/core';
import { formatDate } from '../../../utils/dateUtils';
import { joinClassNames } from '../../../utils/classNames';
import classes from './Timeline.module.css';

const TOOLTIP_DELAY_MILLISECONDS = 350;
const ROW_GAP_IN_PIXELS = 2;

const BookingBlock = forwardRef(
  ({ block, laneRowCount, laneHeight, isOwnBooking, isHighlighted, isFocusable, onSelect, onFocus }, ref) => {
    const { t } = useTranslation();
    const rowHeight = laneHeight / laneRowCount;
    const ownerLabel = isOwnBooking ? t('timeline.you') : block.booking.userName || t('timeline.unknownUser');

    const spokenLabel = [
      t('timeline.blockLabel', {
        title: block.booking.title,
        owner: ownerLabel,
        from: formatDate(block.booking.start, 'ddd D MMMM HH:mm'),
        to: formatDate(block.booking.end, 'ddd D MMMM HH:mm')
      }),
      block.continuesBefore ? t('timeline.continuesBefore') : null,
      block.continuesAfter ? t('timeline.continuesAfter') : null,
      block.overlapsAnother ? t('timeline.overlapWarning') : null
    ]
      .filter(Boolean)
      .join('. ');

    const tooltipLabel = `${ownerLabel} — ${block.booking.title} — ${formatDate(
      block.booking.start,
      'D MMM HH:mm'
    )} to ${formatDate(block.booking.end, 'D MMM HH:mm')}`;

    return (
      <Tooltip label={tooltipLabel} openDelay={TOOLTIP_DELAY_MILLISECONDS} multiline maw={360}>
        <UnstyledButton
          ref={ref}
          role="gridcell"
          tabIndex={isFocusable ? 0 : -1}
          aria-label={spokenLabel}
          onFocus={onFocus}
          onClick={(mouseEvent) => {
            mouseEvent.stopPropagation();
            onSelect(block.booking);
          }}
          className={joinClassNames(
            classes.block,
            isOwnBooking && classes.ownBlock,
            isHighlighted && classes.highlightedBlock
          )}
          style={{
            left: `${block.startPercent}%`,
            width: `${block.widthPercent}%`,
            top: block.rowIndex * rowHeight + ROW_GAP_IN_PIXELS,
            height: rowHeight - 2 * ROW_GAP_IN_PIXELS
          }}
        >
          {laneRowCount === 1 && <span className={classes.blockLabel}>{ownerLabel}</span>}
        </UnstyledButton>
      </Tooltip>
    );
  }
);

export default BookingBlock;
