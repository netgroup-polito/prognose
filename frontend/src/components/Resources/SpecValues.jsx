import React from 'react';
import classes from './Resources.module.css';

/**
 * Shows the items of one specification category, such as two different network cards.
 * A single item renders as plain text. Several items each get their own line with a
 * hanging indent, so a long item that wraps is never mistaken for the start of the next.
 * @param {Object} props - Component properties
 * @param {Array<string>} props.items - The items to show
 * @returns {React.ReactNode} The rendered items, or an empty string when there are none
 */
const SpecValues = ({ items }) => {
  if (items.length === 0) return '';
  if (items.length === 1) return items[0];

  return (
    <ul className={classes.specItems}>
      {items.map((item, index) => (
        <li key={`${index}-${item}`} className={classes.specItem}>
          {item}
        </li>
      ))}
    </ul>
  );
};

/**
 * Turns a value that may be missing, a single string or a list into a list of items.
 * @param {string|Array<string>|null|undefined} value - The value to normalise
 * @returns {Array<string>} The items
 */
export const toSpecItems = (value) => {
  if (Array.isArray(value)) return value.filter(Boolean);
  return value ? [value] : [];
};

export default SpecValues;
