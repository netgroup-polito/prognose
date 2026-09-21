/**
 * Gets the name to show for a user: the full name when known, otherwise the username.
 * @param {Object} user - The user
 * @returns {string} The display name
 */
export const describeUserName = (user) =>
  user.firstName && user.lastName ? `${user.firstName} ${user.lastName}` : user.username;

/**
 * Gets the initials to show in a user's avatar.
 * @param {Object} user - The user
 * @returns {string} The stored avatar text, the initials of the full name, or the first letter of the username
 */
export const describeUserInitials = (user) => {
  if (user.avatar) return user.avatar;
  if (user.firstName && user.lastName) return `${user.firstName[0]}${user.lastName[0]}`;
  return user.username ? user.username[0] : 'U';
};

/**
 * Tells whether a user matches what was typed, looking at username, names and email, ignoring case.
 * @param {Object} user - The user
 * @param {string} searchTerm - What was typed
 * @returns {boolean} true when the user matches or nothing was typed
 */
export const matchesUserSearch = (user, searchTerm) => {
  const wanted = searchTerm.trim().toLowerCase();
  if (!wanted) return true;
  return [user.username, user.firstName, user.lastName, user.email].some(
    (value) => value && value.toLowerCase().includes(wanted)
  );
};
