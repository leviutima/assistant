module.exports = ({ config }) => {
  const assistantUrl = process.env.EXPO_PUBLIC_ASSISTANT_URL;
  const issuer = process.env.EXPO_PUBLIC_GATEHOUSE_ISSUER;
  return {
    ...config,
    updates: {
      ...config.updates,
      ...(assistantUrl && { url: `${assistantUrl}/app/update` }),
    },
    extra: { ...config.extra, assistantUrl, issuer },
  };
};
