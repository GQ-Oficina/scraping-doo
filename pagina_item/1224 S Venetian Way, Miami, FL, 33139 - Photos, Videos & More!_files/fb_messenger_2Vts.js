var fb_messenger_div = document.createElement("fb_messenger_div");

var button_text = 'Chat With Us';

if (typeof is_on_agent_site !== 'undefined' && is_on_agent_site === 1) {
    button_text = 'Chat With Me';
} 

try{
    if(window.innerWidth <= 800) {
        fb_messenger_div.innerHTML = "<a id='chat-with-us-link' target='_blank' href='https://m.me/"+ messenger_facebook_username + "' style='z-index:12;bottom:0px;right:5px;position:fixed'><div class='chatbox-launch-button'><div class='chatbox-button-inner-mobile'><div class='chatbox-img-cont' style='display:inline;'><img style='width:35px' src='https://d133rs42u5tbg.cloudfront.net/common/assets/images/chat-icon.png' alt=''></div></div></div></a>";
    } else{
        fb_messenger_div.innerHTML = "<a id='chat-with-us-link' target='_blank' href='https://m.me/"+ messenger_facebook_username + "' style='z-index:12;bottom:0px;right:5px;position:fixed'><div class='chatbox-launch-button'><div class='chatbox-button-inner'><div class='chatbox-img-cont' style='display:inline;'><img style='width:35px' src='https://d133rs42u5tbg.cloudfront.net/common/assets/images/chat-icon.png' alt=''></div><span class='chatbox-button-text' style='position:static; margin-left: 8px;'>"+ button_text +"</span></div></div></a>";
    }
    document.getElementsByTagName('body')[0].appendChild(fb_messenger_div);
}		
	
catch (e) {
    // pass
} 
