import { useState } from 'react';
import { View } from 'react-native';
import { useSession } from '@/lib/session';
import { Button, Screen } from '@/ui';
import { DeleteAccount, DetailsForm } from '@/ui/shared';

export default function Account() {
  const { signOut } = useSession();
  const [ask, setAsk] = useState(false);
  return (
    <Screen title="Your details">
      <DetailsForm />
      <View style={{ flexDirection: 'row', justifyContent: 'space-between', paddingTop: 8 }}>
        <Button look="quiet" title="Sign out" onPress={signOut} style={{ paddingHorizontal: 0 }} />
        <Button look="quiet" title="Delete account" onPress={() => setAsk(true)} style={{ paddingHorizontal: 0 }} />
      </View>
      <DeleteAccount open={ask} onClose={() => setAsk(false)} detail="The school keeps your past classes, without your name. This can't be undone." />
    </Screen>
  );
}
