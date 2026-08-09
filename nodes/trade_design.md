### DESCRIBE UR FULL PIPELINE!

Several parts! 

Part 1: are they pairs? *sort of done*
Part 2: Analysis *sort of done*
^^^ working concept. now for actual bot!

Part 3: Live Data testing *not done correctly*
**** client interface
 I want to be able to pass a client (like an interface in golfing) that basically mocks the E*Trade api exactly - same responses and request types -> But pulls from a historical database. I want this mock to be configured with a 

Pipeline: download all stock data **(for stocks we are willing to trade)

ok so what we doin now is tryna get alll the live data prompt:
In go we are going to build a live trading bot! Yay! Be excited!
-> using https://github.com/alpacahq/alpaca-trade-api-go/tree/master 
Use golang to implement this. I here is the pseudocode for the main function, and the interfaces i'd like you to develop. Please keep this super small and minimal. i want the code to be very clean and easy tp read.. i want it to start out in paper trading mode. i also want to be able to create tests for the client and everything using stub interfaces. i want to use iex data.

psuedocode:

type position {} //TODO

type pair struct {
    chan data
    client Client
    shouldEnter func(data) // simple mean reversion
    shouldExit func(data) //
    currentPosition position
} //data from csv, Please modify or implement here

type client interface {}
    func stream() /// Please modify or implement here
}
func main():
    pairs = load_pairs("some_file.csv")
    /*
        a csv containing data of format - here and first row
            symbol1,symbol2,pair_name,correlation,spread_mean,spread_std,spread_autocorr,data_points,price_ratio,quality_score
            CCL,CUK,CCL_CUK,0.9939803855183239,0.0975811296239443,0.007268155364931777,0.9074401631216794,502,1.0970072144626237,0.7243605295085429

        for each pair, create and start a job 
    */
    for pair in pairs:
        setStrategy(pair)
        start job(pair)
    data = client.stream()  Please modify or implement here below
    as stream data comes in:
        -> feed data to input channel of each job

    if err:
        client.cancelOrders 
        exit()
        
func job(pair) {
    on data from channel {
        if pair.position == entered() {
            order = pair.shouldExit(data)
        }
        order = pair.shouldEnter(data)
        if order != nil {
            job.client.placeorder(order)
            job.position update
        }
    }
}

func shouldEnter(data) {
    // please implement a single simple mean reversion strategy for these in a separate file. 
}

func shouldExit(data) {

}