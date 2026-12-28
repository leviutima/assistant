module.exports = ({ config }) => ({
  ...config,
  extra: {
    ...config.extra,
    assistantUrl: process.env.EXPO_PUBLIC_ASSISTANT_URL,
    issuer: process.env.EXPO_PUBLIC_GATEHOUSE_ISSUER,
  },
});
