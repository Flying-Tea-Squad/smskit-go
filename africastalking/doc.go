// Package africastalking implements smskit capabilities for the Africa's Talking
// SMS API (https://developers.africastalking.com/docs/sms/overview).
//
// Configure a client with an application username and API key, then send
// single messages through smskit.SMSSender or multi-recipient batches through
// Client.SendBulkSMS:
//
//	client, err := africastalking.New(africastalking.Config{
//		Username: "sandbox",
//		APIKey:   os.Getenv("AT_API_KEY"),
//		Sandbox:  true,
//	})
//	if err != nil {
//		return err
//	}
//	res, err := client.SendSMS(ctx, smskit.SMSMessage{
//		To:   "+254711000000",
//		Body: "Hello from smskit",
//	})
//
// SendSMS and SendBulkSMS never retry on transport or server failures because a
// connection error after dispatch could deliver a message twice.
package africastalking
