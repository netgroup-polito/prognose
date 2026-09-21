/**
 * Joins CSS class names, skipping the ones that are empty or switched off.
 * @param {...(string|false|null|undefined)} classNames - Class names, or falsy values to skip
 * @returns {string} The class names separated by spaces
 */
export const joinClassNames = (...classNames) => classNames.filter(Boolean).join(' ');
